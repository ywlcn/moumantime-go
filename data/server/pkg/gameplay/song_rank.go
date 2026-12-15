package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"strconv"
)

// Local weekly rules authorized for the compatibility server. Presentation
// uses the native activity163 contract; no payment or cross-server service.
const SongRankActivityID int64 = 831
const songRankMile int64 = 100
const songRankOnceLimit int64 = 1000
const songRankRemainder int64 = 100001
const songRankTributed int64 = 100002
const songRankCar int64 = 100003

var songRankItems = [...]int64{154100, 154101, 154102}
var songRankPoints = [...]int64{10, 30, 100}

func songRankItem(id int64) int {
	for i, v := range songRankItems {
		if v == id {
			return i
		}
	}
	return -1
}
func SongRankDefinition() ActivityDefinition {
	return activityDefinitionByID(SongRankActivityID)
}
func SongRankParams() []any {
	out := []any{}
	for _, v := range [][2]string{{"SONGRANK_TRIBUTE_ITEM", "154100|154101|154102"}, {"SONGRANK_TRIBUTE_POINT", "10|30|100"}, {"SONGRANK_TRIBUTE_ITEM_WEIGHT", "70|25|5"}, {"SONGRANK_TRIBUTE_ITEM_MILE", "100"}, {"SONGRANK_TRIBUTE_ONCE_LIMIT", "1000"}} {
		out = append(out, map[string]any{"param": v[0], "value": v[1]})
	}
	return out
}

// Called only from a real one-shot arrival, inside its authoritative transaction.
// Old/backdated arrivals and trips crossing the weekly boundary do not mint
// new event items. Stock carries forward; score and unfinished miles do not.
func (e *Engine) songRankTravelAward(r *storage.Role, a *Award, distance, departurePeriod int64) error {
	start, _, _ := e.activityPeriod()
	if Get(r, Key(2004, 5901)) == 0 || !e.activityOpen() || departurePeriod != start {
		return nil
	}
	if distance <= 0 || distance > 1000000 {
		return Deny("invalid tribute journey distance")
	}
	p, err := e.activityProgress(r, SongRankActivityID)
	if err != nil {
		return err
	}
	rem := p.Progress[songRankRemainder]
	if rem < 0 || rem >= songRankMile {
		return Deny("invalid tribute journey remainder")
	}
	n := (rem + distance) / songRankMile
	counts := [3]int64{}
	for i := int64(0); i < n; i++ {
		idx, er := bookRoll([]int64{70, 25, 5})
		if er != nil {
			return er
		}
		counts[idx]++
	}
	for i, n := range counts {
		if n > 0 {
			if err = e.Grant(r, a, songRankItems[i], n); err != nil {
				return err
			}
		}
	}
	p.Progress[songRankRemainder] = (rem + distance) % songRankMile
	return saveActivityProgress(r, SongRankActivityID, p)
}

func (e *Engine) SongRankTribute(r *storage.Role, tid, count int64) (any, error) {
	idx := songRankItem(tid)
	if r.ID <= 0 || r.Account == "" || Get(r, 1061) <= 0 || Get(r, Key(2004, 5901)) == 0 {
		return nil, Deny("tribute role or module unavailable")
	}
	if !e.activityOpen() {
		return nil, Deny("tribute period ended")
	}
	if idx < 0 || count < 1 || count > songRankOnceLimit {
		return nil, Deny("invalid tribute item or count")
	}
	p, err := e.activityProgress(r, SongRankActivityID)
	if err != nil {
		return nil, err
	}
	points := songRankPoints[idx] * count
	if p.Score < 0 || p.Score > songSafeMax-points || p.Progress[songRankTributed] < 0 || p.Progress[songRankTributed] > songSafeMax-count {
		return nil, Deny("tribute score overflow")
	}
	if err = Spend(r, tid, count); err != nil {
		return nil, err
	}
	p.Score += points
	p.Progress[songRankTributed] += count
	p.Progress[songRankCar] = max(int64(1), Get(r, 14164))
	p.Joined = true
	if err = saveActivityProgress(r, SongRankActivityID, p); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func songRankResult(list []RankRow, states map[int64]*ActivityProgress, myRank, score int64) any {
	rows := []any{}
	for _, v := range list {
		if len(rows) >= 100 {
			break
		}
		rows = append(rows, map[string]any{"id": v.ID, "rank": v.Rank, "score": v.Score, "param": v.Param, "extra": fmt.Sprint(max(int64(1), states[v.ID].Progress[songRankCar]))})
	}
	return map[string]any{"list": rows, "myRank": myRank, "myValue": score}
}

type songRankReceipt struct{ Sequence, Tid, Count int64 }

// Receipts are persisted with the debit. New sessions have unpredictable nonces;
// stale sequences fail closed and only the most recent matching command replays.
func (e *Engine) SongRankTributeRequest(r *storage.Role, nonce string, sequence, tid, count int64) (any, error) {
	if !SongRankNonceLive(nonce, e.Sec()) || sequence <= 0 || sequence > songSafeMax {
		return nil, Deny("invalid tribute receipt")
	}
	receipts := map[string]songRankReceipt{}
	if raw := r.Data["song-rank-receipts"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &receipts); err != nil {
			return nil, Deny("invalid tribute receipts")
		}
	}
	for key := range receipts {
		if !SongRankNonceLive(key, e.Sec()) {
			delete(receipts, key)
		}
	}
	if prev, ok := receipts[nonce]; ok {
		if sequence < prev.Sequence {
			return nil, Deny("stale tribute request")
		}
		if sequence == prev.Sequence {
			if tid != prev.Tid || count != prev.Count {
				return nil, Deny("tribute sequence reused")
			}
			return map[string]any{}, nil
		}
	} else if len(receipts) >= 256 {
		return nil, Deny("tribute session receipt limit")
	}
	out, err := e.SongRankTribute(r, tid, count)
	if err != nil {
		return nil, err
	}
	receipts[nonce] = songRankReceipt{sequence, tid, count}
	raw, err := json.Marshal(receipts)
	if err != nil {
		return nil, err
	}
	if r.Data == nil {
		r.Data = map[string]json.RawMessage{}
	}
	r.Data["song-rank-receipts"] = raw
	return out, nil
}

func SongRankNonceLive(nonce string, now int64) bool {
	if len(nonce) != 48 {
		return false
	}
	created, err := strconv.ParseInt(nonce[:16], 16, 64)
	return err == nil && created > 0 && created <= now && now-created < 8*86400
}
