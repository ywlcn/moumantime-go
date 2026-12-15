package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func sixCampPeakAddMerit(m *SixCampPeakMilitary, n int64) error {
	if n < 0 || m.Merit < 0 || m.Merit > 9007199254740991-n {
		return Deny("peak merit overflow")
	}
	m.Merit += n
	return nil
}

func sixCampPeakAppendReport(v *SixCampPeakMapState, id, at, tile, score int64, mine, enemy map[string]any) {
	if v.Reports.Personal == nil {
		v.Reports.Personal = map[int64][]map[string]any{}
	}
	list := append(v.Reports.Personal[id], map[string]any{"time": at / 1000, "tileTid": tile, "score": score, "myLossInfo": mine, "enemyLossInfo": enemy})
	if len(list) > 50 {
		list = list[len(list)-50:]
	}
	v.Reports.Personal[id] = list
}
func sixCampPeakAppendCity(shared *storage.Role, v *SixCampPeakMapState, u *UnionRegistry, attacker, oldCamp, at, city int64, won bool) error {
	if v.Reports.Cities == nil {
		v.Reports.Cities = map[int64][]map[string]any{}
	}
	enemy := int64(0)
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return err
	}
	if roster == nil {
		return Deny("peak frozen roster missing")
	}
	for i, c := range roster.Candidates {
		if i < 12 && int64(101+i) == oldCamp {
			enemy = c.UnionID
			break
		}
	}
	appendRow := func(id, other, kind int64, result bool) {
		if id <= 0 {
			return
		}
		name := ""
		if g := u.Guilds[other]; g != nil {
			name = g.Name
		}
		list := append(v.Reports.Cities[id], map[string]any{"time": at / 1000, "city": city, "type": kind, "result": result, "enemyUnionId": other, "enemyUnionName": name})
		if len(list) > 50 {
			list = list[len(list)-50:]
		}
		v.Reports.Cities[id] = list
	}
	appendRow(attacker, enemy, 1, won)
	appendRow(enemy, attacker, 2, !won)
	return nil
}

// Local rule: one achievement unit for each actually removed opposing troop/NPC/wall HP.
// Durable peak Merit and the shared achievement inventory commit together; no 812 score ledger mutation.
func (e *Engine) sixCampPeakGrantMerit(r *storage.Role, n int64) error {
	item := e.Config.Get("Item", 139002)
	if item == nil || item.N("type") != 5 || n < 0 {
		return Deny("invalid peak merit")
	}
	if n == 0 {
		return nil
	}
	lifetime, err := readPrivate[int64](r, "six-camp-peak:merit-lifetime")
	if err != nil {
		return err
	}
	if lifetime < 0 || lifetime > 9007199254740991-n {
		return Deny("peak lifetime merit overflow")
	}
	for _, key := range []int64{Key(13005, 139002), Key(2005, 139002)} {
		if n > 9007199254740991-Get(r, key) {
			return Deny("peak merit overflow")
		}
	}
	for _, key := range []int64{Key(13005, 139002), Key(2005, 139002)} {
		r.Set(key, Get(r, key)+n)
	}
	if err = e.sixCampPeakAchievementAdd(r, n); err != nil {
		return err
	}
	return writePrivate(r, "six-camp-peak:merit-lifetime", lifetime+n)
}
func (e *Engine) SixCampPeakReports(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 815 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("peak locked")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Entered[actor.ID].Union != g.ID {
		return nil, Deny("peak current entry required")
	}
	var list []map[string]any
	field := ""
	switch op {
	case "getSelfReport":
		list = v.Reports.Personal[actor.ID]
		field = "reportList"
	case "getCityReport":
		list = v.Reports.Cities[g.ID]
		field = "cityReportList"
	default:
		return nil, Deny("unknown peak report")
	}
	if list == nil {
		list = []map[string]any{}
	}
	return map[string]any{field: list}, nil
}
