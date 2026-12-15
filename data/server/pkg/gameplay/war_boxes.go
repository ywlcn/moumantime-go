package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarBoxRecord struct {
	PlayerID int64 `json:"playerId" msgpack:"playerId"`
	SendSec  int64 `json:"sendSec" msgpack:"sendSec"`
	DayCount int64 `json:"dayCount" msgpack:"dayCount"`
	Count    int64 `json:"count" msgpack:"count"`
}
type warBoxGuild struct {
	Pending map[int64]map[int64]int64
	Records map[int64]*WarBoxRecord
}
type warBoxReceipt struct {
	Sequence    int64
	Fingerprint string
	Result      json.RawMessage
}
type warBoxWorld struct{ Guilds map[int64]*warBoxGuild }

func (e *Engine) WarBoxOpeningRecord(r *storage.Role, id int64, a *Award) error {
	if Get(r, 63041) == 0 || a == nil {
		return nil
	}
	selected := int64(-1)
	for _, row := range e.Config.Tables["WarAward"] {
		if n := row.N("round"); n <= Get(r, 52041) && n > selected {
			selected = n
		}
	}
	found := false
	for _, row := range e.Config.Tables["WarAward"] {
		if row.N("round") == selected && row.N("item") == id {
			found = true
		}
	}
	if !found {
		return nil
	}
	for i, key := range a.IDs {
		tid := key / 100000
		n := a.Counts[i]
		old := Get(r, Key(4041, tid))
		if n < 0 || old > 9007199254740991-n {
			return Deny("chest record overflow")
		}
		r.Set(Key(4041, tid), old+n)
	}
	return nil
}

// Authorized local allocation: each gift creates one claimable configured box
// for each actual member at send time. New joiners never inherit old allocations.
func (e *Engine) WarBoxes(shared, actor *storage.Role, op string, args gameconfig.Row, nonce string, seq int64) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := unions.ForRole(actor.ID)
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	w, err := readPrivate[warBoxWorld](shared, "war:boxes:v1")
	if err != nil {
		return nil, err
	}
	if w.Guilds == nil {
		w.Guilds = map[int64]*warBoxGuild{}
	}
	b := w.Guilds[g.ID]
	if b == nil {
		b = &warBoxGuild{Pending: map[int64]map[int64]int64{}, Records: map[int64]*WarBoxRecord{}}
		w.Guilds[g.ID] = b
	}
	if b.Pending == nil {
		b.Pending = map[int64]map[int64]int64{}
	}
	if b.Records == nil {
		b.Records = map[int64]*WarBoxRecord{}
	}
	list := func(p map[int64]int64) []any {
		out := []any{}
		ids := []int64{}
		for id, n := range p {
			if n > 0 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			out = append(out, map[string]any{"tid": id, "count": p[id]})
		}
		return out
	}
	if op == "getBoxList" {
		return list(b.Pending[actor.ID]), nil
	}
	if op == "boxRecord" {
		out := []any{}
		ids := []int64{}
		for id := range b.Records {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			out = append(out, b.Records[id])
		}
		return out, nil
	}
	if op != "useBox" && op != "getBox" {
		return nil, Deny("unknown chest operation")
	}
	if !SongRankNonceLive(nonce, e.Sec()) || seq <= 0 || seq > 9007199254740991 {
		return nil, Deny("invalid chest receipt")
	}
	receipts, err := readPrivate[map[string]warBoxReceipt](actor, "war:box-receipts")
	if err != nil {
		return nil, err
	}
	if receipts == nil {
		receipts = map[string]warBoxReceipt{}
	}
	for key := range receipts {
		if !SongRankNonceLive(key, e.Sec()) {
			delete(receipts, key)
		}
	}
	fingerprintBytes, _ := json.Marshal([]any{op, g.ID, args})
	fingerprint := string(fingerprintBytes)
	if previous, ok := receipts[nonce]; ok {
		if seq < previous.Sequence {
			return nil, Deny("stale chest request")
		}
		if seq == previous.Sequence {
			if previous.Fingerprint != fingerprint {
				return nil, Deny("chest sequence reused")
			}
			var out any
			err = json.Unmarshal(previous.Result, &out)
			return out, err
		}
	} else if len(receipts) >= 256 {
		return nil, Deny("chest session capacity")
	}
	var out any
	if op == "useBox" {
		cfg := e.Config.Get("WarAward", args.N("tid"))
		round := Get(actor, 52041)
		selected := int64(-1)
		for _, row := range e.Config.Tables["WarAward"] {
			if n := row.N("round"); n <= round && n > selected {
				selected = n
			}
		}
		if cfg == nil || cfg.N("round") != selected || cfg.N("gift") <= 0 || cfg.N("item") <= 0 {
			return nil, Deny("invalid current round gift")
		}
		now := e.Sec()
		day := (now + 28800) / 86400
		week := (day + 3) / 7
		seconds := (now + 28800) % 86400
		window := e.Config.Constants.A("WAR_BOX_SEND_TIME")
		if len(window) != 2 || seconds < gameconfig.Number(window[0]) || seconds > gameconfig.Number(window[1]) {
			return nil, Deny("outside chest sending hours")
		}
		record := b.Records[actor.ID]
		if record == nil {
			record = &WarBoxRecord{PlayerID: actor.ID}
			b.Records[actor.ID] = record
		}
		if (record.SendSec+28800)/86400 != day {
			record.DayCount = 0
		}
		if ((record.SendSec+28800)/86400+3)/7 != week {
			record.Count = 0
		}
		limit := e.Config.Constants.N("WAR_BOX_SEND_LIMIT")
		if limit <= 0 || record.DayCount >= limit {
			return nil, Deny("daily chest sending limit")
		}
		item := cfg.N("item")
		for id := range g.Members {
			if b.Pending[id][item] >= 1000000 {
				return nil, Deny("unclaimed chest capacity")
			}
		}
		if err = Spend(actor, cfg.N("gift"), 1); err != nil {
			return nil, err
		}
		for id := range g.Members {
			if b.Pending[id] == nil {
				b.Pending[id] = map[int64]int64{}
			}
			b.Pending[id][item]++
		}
		record.SendSec = now
		record.DayCount++
		record.Count++
		out = []any{map[string]any{"tid": item, "count": int64(1)}}
	} else {
		ids, counts := args.A("tidList"), args.A("countList")
		if len(ids) == 0 || len(ids) != len(counts) || len(ids) > 1000 {
			return nil, Deny("invalid chest claim")
		}
		needs := map[int64]int64{}
		for i, v := range ids {
			id, n := gameconfig.Number(v), gameconfig.Number(counts[i])
			if id <= 0 || n <= 0 || n > 1000000 || needs[id] > 1000000-n {
				return nil, Deny("invalid chest amount")
			}
			needs[id] += n
		}
		for id, n := range needs {
			if b.Pending[actor.ID][id] < n {
				return nil, Deny("unearned chest claim")
			}
		}
		award := &Award{IDs: []int64{}, Counts: []int64{}}
		keys := []int64{}
		for id := range needs {
			keys = append(keys, id)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for _, id := range keys {
			if err = e.Grant(actor, award, id, needs[id]); err != nil {
				return nil, err
			}
			b.Pending[actor.ID][id] -= needs[id]
		}
		out = award
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	receipts[nonce] = warBoxReceipt{seq, fingerprint, raw}
	if err = writePrivate(actor, "war:box-receipts", receipts); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "war:boxes:v1", w); err != nil {
		return nil, err
	}
	return out, nil
}
