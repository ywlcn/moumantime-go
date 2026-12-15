package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampPeakHunt struct {
	Period, Used, Earned int64
	Claimed              map[int64]bool
}

func (e *Engine) sixCampPeakHuntState(r *storage.Role) (*SixCampPeakHunt, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampPeakHunt](r, "six-camp-peak:hunt")
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != start {
		m, er := e.sixCampPeakMilitary(r)
		if er != nil {
			return nil, er
		}
		v = &SixCampPeakHunt{Period: start, Earned: m.Merit, Claimed: map[int64]bool{}}
	}
	if v.Claimed == nil {
		v.Claimed = map[int64]bool{}
	}
	return v, nil
}
func (e *Engine) sixCampPeakAchievementAdd(r *storage.Role, n int64) error {
	v, err := e.sixCampPeakHuntState(r)
	if err != nil {
		return err
	}
	if n < 0 || v.Earned > 9007199254740991-n {
		return Deny("peak achievement overflow")
	}
	v.Earned += n
	r.Set(Key(16063, 8151280), v.Earned)
	return writePrivate(r, "six-camp-peak:hunt", v)
}
func (e *Engine) SixCampPeakHuntScore(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	start, _, _ := e.activityPeriod()
	if args.N("activityId") != 815 || Get(actor, Key(2004, 1034)) == 0 || e.Sec() < start+24*3600 || e.Sec() >= start+168*3600 {
		return nil, Deny("peak hunting unavailable")
	}
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": 815})
	if err != nil {
		return nil, err
	}
	b := base.(map[string]any)
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	world, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	en := world.Entered[actor.ID]
	if b["floor"] != int64(10000) || en.Account != actor.Account || en.Union != m.Union || en.Union != b["unionId"] || m.Union == 0 {
		return nil, Deny("peak current frozen entry required")
	}
	e.sixCampPeakMilitaryTick(m)
	v, err := e.sixCampPeakHuntState(actor)
	if err != nil {
		return nil, err
	}
	count := args.N("count")
	if count <= 0 || count > m.Merit/100-v.Used || count > m.Reserve || count > 9007199254740991/10 {
		return nil, Deny("peak hunting quota or reserves insufficient")
	}
	v.Used += count
	m.Reserve -= count
	if err = writePrivate(actor, "six-camp-peak:hunt", v); err != nil {
		return nil, err
	}
	if err = e.sixCampPeakGrantMerit(actor, count*10); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, "six-camp-peak:military", m); err != nil {
		return nil, err
	}
	return map[string]any{"gainScore": count * 10}, nil
}
func (e *Engine) SixCampPeakAchievementConditions(r *storage.Role) ([]any, []any, error) {
	v, err := e.sixCampPeakHuntState(r)
	if err != nil {
		return nil, nil, err
	}
	configs, data := []any{}, []any{}
	r.Set(Key(16063, 8151280), v.Earned)
	for i, n := range sixCampMeritThresholds {
		id := int64(12801 + i)
		configs = append(configs, map[string]any{"activityId": 815, "conditionId": id, "type": 128, "title": "军功成就", "desc": "累计获得{0}军功", "param": []string{fmt.Sprint(n), "0"}, "rewards": sixCampCatalogRewards(sixCampTaskThemeRewards(815, i)), "masterRewards": "", "extendParam": "", "extendParam2": "", "jumpId": 0, "group": 1, "refresh": 0, "limitOptionalGroup": 0, "serverRound": 1})
		data = append(data, map[string]any{"conditionId": id, "value": fmt.Sprint(v.Earned), "getReward": v.Claimed[id], "getMasterRewards": false, "multiReward": []any{}, "infinites": 0})
	}
	return configs, data, nil
}
func (e *Engine) SixCampPeakAchievementClaim(r *storage.Role, ids []int64) (*Award, error) {
	if Get(r, Key(2004, 1034)) == 0 || len(ids) == 0 || len(ids) > len(sixCampMeritThresholds) {
		return nil, Deny("peak achievement unavailable")
	}
	v, err := e.sixCampPeakHuntState(r)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		i := id - 12801
		if i < 0 || i >= int64(len(sixCampMeritThresholds)) || seen[id] || v.Claimed[id] || v.Earned < sixCampMeritThresholds[i] {
			return nil, Deny("peak achievement incomplete or claimed")
		}
		seen[id] = true
	}
	a := NewAward()
	for _, id := range ids {
		if err = e.grantActivitySlots(r, a, sixCampCatalogSlots(sixCampTaskThemeRewards(815, int(id-12801))), nil, 1); err != nil {
			return nil, err
		}
		v.Claimed[id] = true
	}
	if err = writePrivate(r, "six-camp-peak:hunt", v); err != nil {
		return nil, err
	}
	return a, nil
}
