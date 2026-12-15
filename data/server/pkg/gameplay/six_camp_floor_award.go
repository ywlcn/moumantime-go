package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampFloorProgress struct {
	Period, MaxFloor int64
	Claimed          map[int64]bool
}

func (e *Engine) sixCampFloorProgress(actor *storage.Role) (*SixCampFloorProgress, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampFloorProgress](actor, "six-camp:floor-progress")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampFloorProgress{Period: start, Claimed: map[int64]bool{}}
	}
	if v.Claimed == nil {
		v.Claimed = map[int64]bool{}
	}
	actor.Set(47147, v.MaxFloor)
	for _, floor := range []int64{10000, 10001, 10002} {
		actor.Set(Key(46147, floor), v.Claimed[floor])
	}
	return v, nil
}
func (e *Engine) SixCampFloorProject(shared, actor *storage.Role) error {
	v, err := e.sixCampFloorProgress(actor)
	if err != nil {
		return err
	}
	world, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	guild := u.ForRole(actor.ID)
	if guild != nil && world.Unions[guild.ID] != nil && world.EnteredUnion[actor.ID] == guild.ID && world.Entered[actor.ID] == world.Unions[guild.ID].Group {
		v.MaxFloor = 10000
		actor.Set(47147, 10000)
	}
	return writePrivate(actor, "six-camp:floor-progress", v)
}
func (e *Engine) SixCampGainFloorAward(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || args.N("floorId") != 10000 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp floor award unavailable")
	}
	start, _, _ := e.activityPeriod()
	if e.Sec() < start+3600 || e.Sec() >= start+144*3600 {
		return nil, Deny("six camp floor award outside claim window")
	}
	if err := e.SixCampFloorProject(shared, actor); err != nil {
		return nil, err
	}
	progress, err := e.sixCampFloorProgress(actor)
	if err != nil {
		return nil, err
	}
	if progress.MaxFloor < 10000 || progress.Claimed[10000] {
		return nil, Deny("six camp floor not reached or award claimed")
	}
	// Bounded local first-floor reward; no unimplemented floor is awarded.
	award := NewAward()
	if err = e.Grant(actor, award, 101000, specialFixedReward("Floor")); err != nil {
		return nil, err
	}
	progress.Claimed[10000] = true
	actor.Set(Key(46147, 10000), true)
	if err = writePrivate(actor, "six-camp:floor-progress", progress); err != nil {
		return nil, err
	}
	return map[string]any{"awardData": award}, nil
}
