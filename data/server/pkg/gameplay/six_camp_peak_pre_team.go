package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type sixCampPeakPreEntry struct {
	id, kind int64
	pre      bool
}

func sixCampPeakPreOrder(all map[int64]*SixCampPeakMilitary) []sixCampPeakPreEntry {
	out := []sixCampPeakPreEntry{}
	for id, m := range all {
		for k, t := range m.Troops {
			out = append(out, sixCampPeakPreEntry{id, k, t.PreTeam})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pre != out[j].pre {
			return out[i].pre
		}
		if out[i].id != out[j].id {
			return out[i].id < out[j].id
		}
		return out[i].kind < out[j].kind
	})
	return out
}
func (e *Engine) sixCampPeakSyncPreTeams(v *SixCampPeakMapState, all map[int64]*SixCampPeakMilitary) {
	for id, m := range all {
		for k, t := range m.Troops {
			if t.PreTeam {
				at, err := e.sixCampPeakCanonicalTile(t.Home)
				tile := v.Tiles[at]
				if err != nil || t.Count <= 0 || t.Moving || tile == nil || tile.Camp != m.Camp || tile.WallHP <= 0 || e.Config.Get("SixCampTile", at).N("city") == 0 {
					t.PreTeam = false
				}
			}
			if march := v.Marches[sixCampMarchKey(id, k)]; march != nil {
				march.Info.PreTeam = t.PreTeam
			}
		}
	}
}
func (e *Engine) SixCampPeakSetPre(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	base, err := e.SixCampPeakBootstrap(shared, actor, "playerBaseData", gameconfig.Row{"activityId": args.N("activityId")})
	if err != nil {
		return nil, err
	}
	rank := gameconfig.Number(base.(map[string]any)["selfRank"])
	start, _, _ := e.activityPeriod()
	if rank < 1 || rank > 12 || e.Sec() < start+24*3600 || e.Sec() >= start+144*3600 {
		return nil, Deny("peak pre-team participant or phase unavailable")
	}
	kind := args.N("soldierType")
	if e.Config.Get("SoldierType", kind) == nil {
		return nil, Deny("invalid peak soldier type")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	entry, ok := v.Entered[actor.ID]
	if g == nil || !ok || entry.Account != actor.Account || entry.Union != g.ID || m.Union != g.ID {
		return nil, Deny("peak pre-team entry required")
	}
	troop := m.Troops[kind]
	if troop == nil {
		return nil, Deny("peak real troop required")
	}
	if !args.B("quit") {
		if troop.Moving || troop.Count <= 0 {
			return nil, Deny("peak stationary soldiers required")
		}
		at, er := e.sixCampPeakCanonicalTile(troop.Home)
		if er != nil {
			return nil, er
		}
		tile, er := e.sixCampPeakEnsureTile(v, m, at)
		if er != nil {
			return nil, er
		}
		city := e.Config.Get("SixCampTile", at).N("city")
		if city == 0 || tile.Camp != m.Camp || tile.WallHP <= 0 {
			return nil, Deny("peak owned fortified city required")
		}
		if city == e.Config.Get("SixCampType", m.Camp).N("city") && troop.Count <= 1 {
			return nil, Deny("peak home troop minimum")
		}
		troop.PreTeam = true
	} else {
		troop.PreTeam = false
	}
	key := sixCampMarchKey(actor.ID, kind)
	if v.Marches[key] == nil {
		v.Marches[key] = &SixCampMarch{Account: actor.Account, UnionID: g.ID, Group: e.GroupID(), Period: start, Info: SixCampPathInfo{PlayerID: actor.ID, SoldierType: kind, CurTile: troop.Home, PathList: []int64{}}}
	}
	v.Marches[key].Info.PreTeam = troop.PreTeam
	if err = writePrivate(actor, "six-camp-peak:military", m); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}
