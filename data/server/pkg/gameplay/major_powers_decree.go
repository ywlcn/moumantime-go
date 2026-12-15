package gameplay

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const MajorDecreeWorldKey = "major-powers:decrees:v1"
const majorProgressKey = "major-powers:progress:v1"

type majorProgress struct {
	Version             int
	At, Remainder, Rate int64
	Account             string
}
type MajorDecreeMember struct {
	PlayerID          int64  `json:"playerId" msgpack:"playerId"`
	Figure            int64  `json:"figure" msgpack:"figure"`
	Name              string `json:"name" msgpack:"name"`
	ServerID          int64  `json:"serverId" msgpack:"serverId"`
	Account           string `json:"account" msgpack:"-"`
	Kind              string `json:"kind" msgpack:"-"`
	At, Claimed, Unit int64
	JoinSequence      int64
}
type MajorDecree struct {
	Index, Tid, By, At, Server, End int64
	Account                         string
	Members                         map[int64]*MajorDecreeMember
	JoinSequence                    int64
}
type MajorDecreeCounter struct {
	Account                string
	Day, Published, Joined int64
}
type MajorDecreeWorld struct {
	Version  int
	Sequence int64
	Records  map[int64]*MajorDecree
	Counters map[int64]*MajorDecreeCounter
}

func readMajorDecrees(r *storage.Role) (*MajorDecreeWorld, error) {
	w, err := readPrivate[*MajorDecreeWorld](r, MajorDecreeWorldKey)
	if err != nil {
		return nil, err
	}
	if w == nil {
		w = &MajorDecreeWorld{Version: 1}
	}
	if w.Version != 1 {
		return nil, Deny("unsupported decree state")
	}
	if w.Records == nil {
		w.Records = map[int64]*MajorDecree{}
	}
	if w.Counters == nil {
		w.Counters = map[int64]*MajorDecreeCounter{}
	}
	return w, nil
}
func MajorDecreePublisher(world *storage.Role, index int64) (int64, error) {
	w, e := readMajorDecrees(world)
	if e != nil {
		return 0, e
	}
	if d := w.Records[index]; d != nil {
		return d.By, nil
	}
	return 0, nil
}

func (e *Engine) MajorDecreeRefreshCounter(world, actor *storage.Role) error {
	w, err := readMajorDecrees(world)
	if err != nil {
		return err
	}
	day := (e.Sec() + 28800) / 86400
	c := w.Counters[actor.ID]
	if c == nil {
		c = &MajorDecreeCounter{Account: actor.Account, Day: day}
		w.Counters[actor.ID] = c
	}
	if c.Account != actor.Account || c.Day > day {
		return Deny("decree counter identity changed")
	}
	if c.Day != day {
		c.Day = day
		c.Joined = 0
		c.Published = 0
	}
	actor.Set(5158, c.Joined)
	return writePrivate(world, MajorDecreeWorldKey, w)
}

// Local v1 accrues only the actor's own occupied seat rate. First observation
// anchors now; it does not invent time before this implementation existed.
func (e *Engine) MajorProgressSettle(b *MajorBoard, roles map[int64]*storage.Role) error {
	maxProgress := e.Config.Constants.N("MAJOR_ADD_DECREE_MAX")
	if maxProgress != 10000 {
		return Deny("invalid decree progress configuration")
	}
	for _, r := range roles {
		if Get(r, Key(2004, 5888)) == 0 {
			continue
		}
		state, err := readPrivate[*majorProgress](r, majorProgressKey)
		if err != nil {
			return err
		}
		now := e.Sec()
		if state == nil {
			state = &majorProgress{Version: 1, At: now, Account: r.Account}
		}
		if state.Version != 1 || state.Account != r.Account || state.At > now || state.Rate < 0 || state.Rate > 10000 || state.Remainder < 0 || state.Remainder >= 3600 {
			return Deny("invalid decree progress state")
		}
		p, err := majorPlayer(r)
		if err != nil {
			return err
		}
		value := gameconfig.Number(p["decree"])
		if value < 0 || value > maxProgress {
			return Deny("invalid decree progress")
		}
		elapsed := now - state.At
		if state.Rate > 0 && value < maxProgress {
			// Saturate before multiplying, so long offline intervals cannot overflow.
			if elapsed >= ((maxProgress-value)*3600+state.Rate-1)/state.Rate {
				value = maxProgress
				state.Remainder = 0
			} else {
				total := elapsed*state.Rate + state.Remainder
				value = min(maxProgress, value+total/3600)
				state.Remainder = total % 3600
			}
		}
		if value == maxProgress {
			state.Remainder = 0
		}
		state.At = now
		state.Rate = 0
		for _, seat := range b.Seats {
			if seat.Occupier == r.ID {
				row := e.Config.Get("MajorPowersSeat", seat.Tid)
				if row == nil {
					return Deny("decree seat configuration missing")
				}
				state.Rate = row.N("add_decree")
				break
			}
		}
		p["decree"] = value
		if err = writePrivate(r, MajorPowersPlayerKey, p); err != nil {
			return err
		}
		if err = writePrivate(r, majorProgressKey, state); err != nil {
			return err
		}
	}
	return nil
}
func decreePublicMember(m *MajorDecreeMember) map[string]any {
	return map[string]any{"playerId": m.PlayerID, "figure": m.Figure, "name": m.Name, "serverId": m.ServerID}
}
func decreeMember(r *storage.Role, kind string, now int64) *MajorDecreeMember {
	name, _ := r.Attributes["7001"].(string)
	return &MajorDecreeMember{PlayerID: r.ID, Figure: Get(r, 3003), Name: name, ServerID: Get(r, 1061), Account: r.Account, Kind: kind, At: now * 1000}
}
func decreeSorted(w *MajorDecreeWorld, server, now int64) []*MajorDecree {
	out := []*MajorDecree{}
	for _, d := range w.Records {
		if d.Server == server && d.End > now {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}
func decreeCounts(d *MajorDecree) (int64, int64) {
	var slaves, joined int64
	for _, m := range d.Members {
		if m.Kind == "slave" {
			slaves++
			joined++
		}
	}
	return slaves, joined
}
func MajorDecreeList(world, actor *storage.Role, now int64) ([]any, error) {
	w, err := readMajorDecrees(world)
	if err != nil {
		return nil, err
	}
	out := []any{}
	board, err := ReadMajorWorld(world)
	if err != nil {
		return nil, err
	}
	for _, d := range decreeSorted(w, Get(actor, 1061), now) {
		m := d.Members[actor.ID]
		joined := m != nil && m.Account == actor.Account
		var unit, claimed int64
		if joined {
			unit = m.Unit
			claimed = m.Claimed
		}
		slave, slaveJoined := decreeCounts(d)
		if b := board.Servers[Get(actor, 1061)]; b != nil {
			slave = max(slave, int64(len(majorChildren(majorRelationState(b), d.By))))
		}
		out = append(out, map[string]any{"index": d.Index, "tid": d.Tid, "by": d.By, "at": d.At, "slave": slave, "slaveJoined": slaveJoined, "joined": joined, "unit": unit, "claimedTs": claimed})
	}
	return out, nil
}
func (e *Engine) decreeConfig(tid int64) (gameconfig.Row, error) {
	row := e.Config.Get("MajorPowersDecree", tid)
	if row == nil || row.N("unit_ts") <= 0 || 1800%row.N("unit_ts") != 0 || len(row.A("gain_tid")) == 0 {
		return nil, Deny("invalid decree configuration")
	}
	for _, key := range []string{"by_gain", "slave_gain", "other_gain"} {
		if len(row.A(key)) != len(row.A("gain_tid")) {
			return nil, Deny("invalid decree award configuration")
		}
	}
	return row, nil
}

func (e *Engine) MajorDecreeAction(world, actor *storage.Role, roles map[int64]*storage.Role, op string, index, page, size int64) (any, error) {
	server := Get(actor, 1061)
	if actor.ID <= 0 || actor.Account == "" || server <= 0 || roles[actor.ID] != actor || Get(actor, Key(2004, 5888)) == 0 {
		return nil, Deny("decree module locked")
	}
	board, err := ReadMajorWorld(world)
	if err != nil {
		return nil, err
	}
	b := board.Servers[server]
	if b == nil || b.Version != 1 {
		return nil, Deny("load major board first")
	}
	for id, r := range roles {
		if r == nil || r.ID != id || r.Account == "" || Get(r, 1061) != server {
			return nil, Deny("decree participant identity changed")
		}
	}
	w, err := readMajorDecrees(world)
	if err != nil {
		return nil, err
	}
	now := e.Sec()
	day := (now + 28800) / 86400
	c := w.Counters[actor.ID]
	if c == nil {
		c = &MajorDecreeCounter{Account: actor.Account, Day: day}
		w.Counters[actor.ID] = c
	}
	if c.Account != actor.Account || c.Day > day {
		return nil, Deny("decree counter identity changed")
	}
	if c.Day != day {
		c.Day = day
		c.Published = 0
		c.Joined = 0
	}
	save := func(data any) (any, error) {
		actor.Set(5158, c.Joined)
		if err := writePrivate(world, MajorDecreeWorldKey, w); err != nil {
			return nil, err
		}
		return data, nil
	}
	if op == "publishDecree" {
		if !majorHasSeat(b, actor.ID) {
			return nil, Deny("decree publishing requires occupied seat")
		}
		if err = e.MajorProgressSettle(b, roles); err != nil {
			return nil, err
		}
		p, er := majorPlayer(actor)
		if er != nil {
			return nil, er
		}
		cost := e.Config.Constants.N("MAJOR_PLAYER_PUBLISH_DECREE_COST")
		limit := e.Config.Constants.N("MAJOR_PLAYER_PUBLISH_DECREE_MAX")
		duration := e.Config.Constants.N("MAJOR_DECREE_DURATION")
		if cost != 10000 || limit != 5 || duration != 8 {
			return nil, Deny("invalid decree limits")
		}
		if c.Published >= limit || gameconfig.Number(p["decree"]) < cost {
			return nil, Deny("decree progress or daily limit")
		}
		rows := e.Config.Tables["MajorPowersDecree"]
		var total int64
		for _, r := range rows {
			if _, er = e.decreeConfig(r.N("tid")); er != nil {
				return nil, er
			}
			weight := r.N("weight")
			if weight <= 0 || weight > 1000000 {
				return nil, Deny("invalid decree weight")
			}
			total += weight
		}
		if total <= 0 || total > 10000000 {
			return nil, Deny("missing decree choices")
		}
		roll, er := rand.Int(rand.Reader, big.NewInt(total))
		if er != nil {
			return nil, er
		}
		pick := roll.Int64()
		var tid int64
		for _, r := range rows {
			pick -= r.N("weight")
			if pick < 0 {
				tid = r.N("tid")
				break
			}
		}
		if w.Sequence >= 9007199254740991 {
			return nil, Deny("decree sequence exhausted")
		}
		w.Sequence++
		d := &MajorDecree{Index: w.Sequence, Tid: tid, By: actor.ID, At: now * 1000, Server: server, End: now + duration*3600, Account: actor.Account, Members: map[int64]*MajorDecreeMember{actor.ID: decreeMember(actor, "publisher", now)}}
		d.JoinSequence = 1
		d.Members[actor.ID].JoinSequence = 1
		w.Records[d.Index] = d
		c.Published++
		p["decree"] = gameconfig.Number(p["decree"]) - cost
		if er = writePrivate(actor, MajorPowersPlayerKey, p); er != nil {
			return nil, er
		}
		return save(map[string]any{"decree": p["decree"], "tid": tid})
	}
	d := w.Records[index]
	if d == nil || d.Server != server || d.End <= now {
		return nil, Deny("decree unavailable or expired")
	}
	publisher := roles[d.By]
	if publisher == nil || publisher.ID != d.By || publisher.Account != d.Account || Get(publisher, 1061) != server {
		return nil, Deny("decree publisher identity changed")
	}
	row, err := e.decreeConfig(d.Tid)
	if err != nil {
		return nil, err
	}
	m := d.Members[actor.ID]
	if m != nil && m.Account != actor.Account {
		return nil, Deny("decree participant identity changed")
	}
	switch op {
	case "joinDecree":
		if m != nil {
			return save(map[string]any{})
		}
		kind := "ordinary"
		relation := majorRelationState(b).Links[actor.ID]
		if relation.Master == d.By && relation.MasterAccount == d.Account && relation.SlaveAccount == actor.Account {
			kind = "slave"
		} else {
			limit := e.Config.Constants.N("MAJOR_PLAYER_DAILY_JOIN_DECREE_LIMIT")
			if limit != 3 || c.Joined >= limit {
				return nil, Deny("daily decree participation limit")
			}
			c.Joined++
		}
		if d.JoinSequence < 1 || d.JoinSequence >= 9007199254740991 {
			return nil, Deny("decree join sequence unavailable")
		}
		d.JoinSequence++
		d.Members[actor.ID] = decreeMember(actor, kind, now)
		d.Members[actor.ID].JoinSequence = d.JoinSequence
		return save(map[string]any{})
	case "getDecreeDetail":
		slaves := []any{}
		ids := []int64{}
		for id, x := range d.Members {
			if x.Kind == "slave" {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			slaves = append(slaves, decreePublicMember(d.Members[id]))
		}
		at, claimed, unit := int64(0), int64(0), int64(0)
		participant := actor.ID != d.By
		if m != nil {
			at = m.At
			claimed = m.Claimed
			unit = m.Unit
			participant = m.Kind == "ordinary"
		} else {
			rel := majorRelationState(b).Links[actor.ID]
			participant = rel.Master != d.By || rel.MasterAccount != d.Account || rel.SlaveAccount != actor.Account
		}
		capacity := int64(len(majorChildren(majorRelationState(b), d.By)))
		capacity = max(capacity, int64(len(slaves)))
		return save(map[string]any{"index": index, "tid": d.Tid, "publisher": d.By, "publishAt": d.At, "slaves": slaves, "slave": capacity, "participant": participant, "at": at, "claimed": claimed, "unit": unit})
	case "getDecreeJoinerList":
		if page < 1 || page > 100000 || size < 1 || size > 60 {
			return nil, Deny("invalid decree page")
		}
		ids := []int64{}
		for id, x := range d.Members {
			if x.Kind == "ordinary" {
				ids = append(ids, id)
			}
		}
		// Persisted join sequence makes this append-only even when the next
		// participant has a smaller role ID or joins in the same millisecond.
		seenSequence := map[int64]bool{}
		for _, id := range ids {
			seq := d.Members[id].JoinSequence
			if seq <= 0 || seq > d.JoinSequence || seenSequence[seq] {
				return nil, Deny("invalid decree join sequence")
			}
			seenSequence[seq] = true
		}
		sort.Slice(ids, func(i, j int) bool { return d.Members[ids[i]].JoinSequence < d.Members[ids[j]].JoinSequence })
		out := []any{}
		start := (page - 1) * size
		for i := start; i < int64(len(ids)) && i < start+size; i++ {
			out = append(out, decreePublicMember(d.Members[ids[i]]))
		}
		return save(map[string]any{"joiners": out})
	case "claimDecreeReward":
		if m == nil {
			return nil, Deny("join decree first")
		}
		step := row.N("unit_ts") * 1000
		if e.Config.Constants.N("MAJOR_DECREE_CLAIM_MAX_UNIT") != 1800 || e.Config.Constants.N("MAJOR_DECREE_CLAIM_MIN_UNIT") != 1 {
			return nil, Deny("invalid decree claim limits")
		}
		maxUnit := e.Config.Constants.N("MAJOR_DECREE_CLAIM_MAX_UNIT") / row.N("unit_ts")
		from := m.At
		if m.Claimed > 0 {
			from = m.Claimed
		}
		if from > now*1000 || m.Unit < 0 || m.Unit > maxUnit {
			return nil, Deny("invalid decree claim state")
		}
		units := min((now*1000-from)/step, maxUnit-m.Unit)
		if units < e.Config.Constants.N("MAJOR_DECREE_CLAIM_MIN_UNIT") {
			return nil, Deny("no decree reward ready")
		}
		gain := "other_gain"
		if m.Kind == "publisher" {
			gain = "by_gain"
		} else if m.Kind == "slave" {
			gain = "slave_gain"
		}
		award := NewAward()
		for i, item := range row.A("gain_tid") {
			n := gameconfig.Number(row.A(gain)[i])
			if n < 0 || n > 9007199254740991/units {
				return nil, Deny("invalid decree reward count")
			}
			if err = e.Grant(actor, award, gameconfig.Number(item), n*units); err != nil {
				return nil, err
			}
		}
		m.Unit += units
		m.Claimed = from + units*step
		return save(map[string]any{"awardData": award, "claimedTs": m.Claimed, "unit": m.Unit})
	default:
		return nil, fmt.Errorf("unknown decree operation %s", op)
	}
}
