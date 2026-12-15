package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampHuntState struct{ Period, Used int64 }

func (e *Engine) sixCampHuntState(actor *storage.Role) (*SixCampHuntState, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampHuntState](actor, "six-camp:hunt")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampHuntState{Period: start}
	}
	ledger, err := e.sixCampScoreLedger(actor)
	if err != nil {
		return nil, err
	}
	// Save the pre-hunt ranked ledger before non-ranked achievement is granted.
	if err = writePrivate(actor, "six-camp:score", ledger); err != nil {
		return nil, err
	}
	actor.Set(36147, max(int64(0), ledger.Score/100-v.Used))
	actor.Set(Key(16063, 8120000+1260), ledger.Score+v.Used*10)
	return v, nil
}
func (e *Engine) sixCampHuntOpen() bool {
	start, _, _ := e.activityPeriod()
	return e.Sec() >= start+96*3600 && e.Sec() < start+168*3600
}

func (e *Engine) SixCampHunt(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 || !e.sixCampHuntOpen() {
		return nil, Deny("six camp hunting unavailable")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	guild := u.ForRole(actor.ID)
	if guild == nil || v.Unions[guild.ID] == nil || v.EnteredUnion[actor.ID] != guild.ID || v.Entered[actor.ID] != v.Unions[guild.ID].Group {
		return nil, Deny("six camp hunting entry required")
	}
	if err = e.SixCampMilitarySync(actor); err != nil {
		return nil, err
	}
	st, err := e.sixCampHuntState(actor)
	if err != nil {
		return nil, err
	}
	count := args.N("count")
	if count <= 0 || count > Get(actor, 36147) || count > Get(actor, 21147) || count > 9007199254740991/10 {
		return nil, Deny("six camp hunting quota or reserves insufficient")
	}
	gain := count * 10
	item := e.Config.Get("Item", 139002)
	if item == nil || item.N("type") != 5 || item.N("effect") != 0 {
		return nil, Deny("six camp hunting achievement unavailable")
	}
	for _, field := range []int64{Key(13005, 139002), Key(2005, 139002)} {
		if Get(actor, field) > 9007199254740991-gain {
			return nil, Deny("six camp hunting score overflow")
		}
	}
	st.Used += count
	if err = writePrivate(actor, "six-camp:hunt", st); err != nil {
		return nil, err
	}
	actor.Set(21147, Get(actor, 21147)-count)
	actor.Set(36147, Get(actor, 36147)-count)
	if _, err = e.sixCampHuntState(actor); err != nil {
		return nil, err
	}
	// Achievement and spendable merit only: never add to ranked merit ledger,
	// hence hunting cannot mint its own future dispatch quota.
	for _, field := range []int64{Key(13005, 139002), Key(2005, 139002)} {
		actor.Set(field, Get(actor, field)+gain)
	}
	return map[string]any{"gainScore": gain}, nil
}
