package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampSettlementRow struct {
	ID, Leader, Flag, Score int64
	Name                    string
}
type SixCampSettlement struct {
	Period, Group int64
	Rows          []SixCampSettlementRow
	Participants  map[int64]bool
}

// Bounded local final standings: actual entered guilds, actual territory score.
// Freeze once on the first final-period access; no synthetic promotion rewards.
func (e *Engine) sixCampSettlement(shared, actor *storage.Role) (*SixCampSettlement, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil {
		return nil, Deny("six camp actual guild required")
	}
	group := v.Unions[g.ID].Group
	key := fmt.Sprintf("six-camp:settlement:%d:%d", v.Period, group)
	out, err := readPrivate[*SixCampSettlement](shared, key)
	if err != nil {
		return nil, err
	}
	if out != nil {
		return out, nil
	}
	out = &SixCampSettlement{Period: v.Period, Group: group, Rows: []SixCampSettlementRow{}, Participants: map[int64]bool{}}
	if e.Sec() < v.Period+144*3600 {
		return out, nil
	}
	metrics, err := e.SixCampGroupMetrics(shared, group)
	if err != nil {
		return nil, err
	}
	for id, reg := range v.Unions {
		guild := u.Guilds[id]
		if reg.Group != group || guild == nil || guild.Members[guild.Leader].ID != guild.Leader {
			continue
		}
		entered := false
		for pid := range guild.Members {
			if v.EnteredUnion[pid] == id && v.Entered[pid] == group {
				entered = true
				out.Participants[pid] = true
			}
		}
		if !entered {
			continue
		}
		out.Rows = append(out.Rows, SixCampSettlementRow{ID: id, Leader: guild.Leader, Flag: guild.Flag, Score: metrics[id].Force, Name: guild.Name})
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Score != out.Rows[j].Score {
			return out.Rows[i].Score > out.Rows[j].Score
		}
		return out.Rows[i].ID < out.Rows[j].ID
	})
	return out, writePrivate(shared, key, out)
}
func (e *Engine) SixCampSettlementProject(shared, actor *storage.Role, out map[string]any) error {
	start, _, _ := e.activityPeriod()
	claimed, err := readPrivate[int64](actor, "six-camp:worship-period")
	if err != nil {
		return err
	}
	actor.Set(Key(10147, start*1000), claimed == start)
	out["firstUnionMasterId"] = int64(0)
	out["top3Union"] = []any{}
	out["canWorship"] = false
	if e.Sec() < start+144*3600 {
		return nil
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil {
		return nil
	}
	w, err := e.sixCampSettlement(shared, actor)
	if err != nil {
		return err
	}
	top := []any{}
	for _, r := range w.Rows[:min(3, len(w.Rows))] {
		top = append(top, map[string]any{"unionId": r.ID, "name": r.Name, "flag": r.Flag, "serverId": r.ID / 10000, "trophies": []any{}, "medalType": []any{}})
	}
	out["top3Union"] = top
	if len(w.Rows) > 0 {
		out["firstUnionMasterId"] = w.Rows[0].Leader
		out["canWorship"] = e.Sec() > start+144*3600+60 && w.Participants[actor.ID] && w.Rows[0].Leader != actor.ID && claimed != start
	}
	return nil
}
func (e *Engine) SixCampWorship(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	start, _, _ := e.activityPeriod()
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 || e.Sec() <= start+144*3600+60 {
		return nil, Deny("six camp worship unavailable")
	}
	w, err := e.sixCampSettlement(shared, actor)
	if err != nil {
		return nil, err
	}
	claimed, err := readPrivate[int64](actor, "six-camp:worship-period")
	if err != nil {
		return nil, err
	}
	if len(w.Rows) == 0 || !w.Participants[actor.ID] || w.Rows[0].Leader == actor.ID || claimed == start {
		return nil, Deny("six camp worship not eligible or already claimed")
	}
	var champion *storage.Role
	for _, r := range players {
		if r.ID == w.Rows[0].Leader {
			champion = r
			break
		}
	}
	if champion == nil {
		return nil, ErrUnionParticipants
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, specialFixedReward("Worship")); err != nil {
		return nil, err
	}
	if err = e.Grant(champion, NewAward(), 101000, specialFixedReward("Worship")); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "six-camp:worship-period", start); err != nil {
		return nil, err
	}
	actor.Set(Key(10147, start*1000), true)
	return map[string]any{"worshipPlayerId": champion.ID, "awardData": award}, nil
}
