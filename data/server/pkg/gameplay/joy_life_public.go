package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func (e *Engine) JoyLifePublished(r *storage.Role) bool {
	if !e.rotationAllows(JoyLifeActivityID) && !e.rotationAllows(JoyLifeCivilizationActivityID) && !e.rotationAllows(JoyLifeCivilizationAgainActivityID) {
		return false
	}
	start, _, show := e.activityPeriod()
	return r != nil && Get(r, Key(2004, 5150)) > 0 && Get(r, 1061) > 0 && e.Sec() >= start && e.Sec() < show
}

// Rank1203 exposes committed mount allocation rather than a fabricated leaderboard.
func (e *Engine) JoyLifeFactionRank(world, actor *storage.Role, roles []*storage.Role, tid, partition int64) (*ActivityRankListResult, error) {
	if !e.JoyLifePublished(actor) || tid != 1203 || partition != 0 {
		return nil, Deny("joy life faction rank unavailable")
	}
	w, err := e.joyMountWorld(world, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, err
	}
	sect := actor.ID%4 + 1
	if p != nil && p.Period == start && p.SectID > 0 {
		sect = p.SectID
	}
	committed := map[int64]*storage.Role{}
	for _, r := range roles {
		if r != nil {
			committed[r.ID] = r
		}
	}
	committed[actor.ID] = actor
	list := []ActivityRankListRow{}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	for id, m := range w.Members {
		r := committed[id]
		if m.Sect != sect || m.Rank < 1 || r == nil || r.Account != m.Account || Get(r, 1061) != Get(actor, 1061) || Get(r, Key(2004, 5150)) == 0 {
			continue
		}
		v, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if er != nil {
			return nil, er
		}
		if v == nil || v.Period != start || v.SectID != sect {
			continue
		}
		_, power := e.joyLifeProperty(v)
		row := ActivityRankListRow{PlayerID: id, Rank: m.Rank, Value: strconv.FormatInt(power, 10)}
		if id == actor.ID {
			out.RankMsg.MyRank = m.Rank
			out.RankMsg.MyValue = row.Value
			b, er := json.Marshal(row)
			if er != nil {
				return nil, er
			}
			out.RankMsg.MyRankMsg = string(b)
		}
		if m.Rank <= 100 {
			list = append(list, row)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Rank < list[j].Rank })
	b, err := json.Marshal(struct {
		RankInfo []ActivityRankListRow `json:"rankInfo"`
	}{list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(b)
	return out, nil
}
