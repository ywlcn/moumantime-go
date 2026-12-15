package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SixCampPeakMarchSync(shared, actor *storage.Role) error {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	for key, march := range v.Marches {
		if march.Info.PlayerID != actor.ID {
			continue
		}
		if g == nil || g.ID != march.UnionID || m.Union != g.ID {
			delete(v.Marches, key)
			continue
		}
		troop := m.Troops[march.Info.SoldierType]
		if troop == nil {
			return Deny("peak march troop missing")
		}
		info := &march.Info
		for len(info.PathList) > 1 && e.sixCampNowMS() >= info.ArriveMs {
			id, er := e.sixCampPeakCanonicalTile(info.PathList[1])
			if er != nil {
				return er
			}
			camp := m.TileCamps[id]
			if tile := v.Tiles[id]; tile != nil {
				camp = tile.Camp
			}
			if len(info.PathList) == 2 && camp != m.Camp {
				return Deny("peak arrival requires all entrants transaction")
			}
			arrived := info.ArriveMs
			info.StartMs = arrived
			info.CurTile = info.PathList[1]
			info.PathList = info.PathList[1:]
			troop.Home = info.CurTile
			troop.ArrivedAt = arrived / 1000
			if len(info.PathList) > 1 {
				info.ArriveMs += e.sixCampStepMs(info.PathList[0], info.SpeedUpCount)
			} else {
				info.ArriveMs = 0
				info.PathList = []int64{}
				troop.Moving = false
			}
		}
	}
	if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
		return err
	}
	return writePrivate(actor, "six-camp-peak:military", m)
}

func (e *Engine) sixCampPeakCheckPath(m *SixCampPeakMilitary, raw []any) ([]int64, error) {
	if len(raw) < 1 || len(raw) > 500 {
		return nil, Deny("invalid peak path length")
	}
	out := []int64{}
	seen := map[int64]bool{}
	for i, v := range raw {
		id := gameconfig.Number(v)
		tile := e.Config.Get("SixCampTile", id)
		if tile == nil || tile.N("mapType") != 2 || seen[id] {
			return nil, Deny("invalid peak path tile")
		}
		seen[id] = true
		if i > 0 && !sixCampNear(e.Config.Get("SixCampTile", out[i-1]), tile) {
			return nil, Deny("peak path not contiguous")
		}
		// Original findTilePath admits the actual origin and destination; only intervening tiles require passage.
		if i > 0 && i < len(raw)-1 && tile.N("ignore_pathFinding") == 0 && m.TileCamps[id] != m.Camp {
			return nil, Deny("peak hostile destination battle not implemented")
		}
		out = append(out, id)
	}
	return out, nil
}

func (e *Engine) SixCampPeakMove(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if op != "move" && op != "speedUp" {
		return nil, Deny("unknown peak movement")
	}
	if _, err := e.SixCampPeakMapCommand(shared, actor, nil, "ping", gameconfig.Row{"activityId": args.N("activityId"), "floorId": int64(10000), "groupId": e.GroupID()}); err != nil {
		return nil, err
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	m, err := e.sixCampPeakMilitary(actor)
	if err != nil {
		return nil, err
	}
	k := args.N("soldierType")
	troop := m.Troops[k]
	if troop == nil || troop.Count <= 0 || Get(actor, Key(2021, k)) != troop.Tid {
		return nil, Deny("peak owned army required")
	}
	key := sixCampMarchKey(actor.ID, k)
	march := v.Marches[key]
	switch op {
	case "move":
		if march != nil && len(march.Info.PathList) > 1 {
			return nil, Deny("peak army moving")
		}
		if e.Sec() < m.Period+26*3600 {
			return nil, Deny("peak battle preparation")
		}
		path, er := e.sixCampPeakCheckPath(m, args.A("pathList"))
		if er != nil {
			return nil, er
		}
		if len(path) < 2 || path[0] != troop.Home {
			return nil, Deny("peak path origin mismatch")
		}
		homeRaw := args.A("homePathList")
		city := e.Config.Get("SixCampType", m.Camp).N("city")
		if len(homeRaw) == 0 && e.Config.Get("SixCampTile", path[len(path)-1]).N("city") == city {
			homeRaw = []any{path[len(path)-1]}
		}
		home, er := e.sixCampPeakCheckPath(m, homeRaw)
		if er != nil {
			return nil, er
		}
		if e.Config.Get("SixCampTile", home[0]).N("city") != city || home[len(home)-1] != path[len(path)-1] {
			return nil, Deny("peak home path mismatch")
		}
		if e.Config.Get("SixCampTile", path[len(path)-1]).N("city") != city {
			troop.AutoTarget = path[len(path)-1]
		}
		troop.AutoReadyMS = 0
		march = &SixCampMarch{Account: actor.Account, UnionID: m.Union, Group: e.GroupID(), Period: m.Period, Info: SixCampPathInfo{PlayerID: actor.ID, SoldierType: k, CurTile: troop.Home, StartMs: e.sixCampNowMS(), ArriveMs: e.sixCampNowMS() + e.sixCampStepMs(path[0], 0), PathList: path}}
		v.Marches[key] = march
		if err = e.sixCampPeakApplySpeed(actor, march); err != nil {
			return nil, err
		}
	case "speedUp":
		if march == nil || len(march.Info.PathList) < 2 || march.Info.SpeedUpCount >= 10 {
			return nil, Deny("peak no eligible march")
		}
		if err = Spend(actor, 101000, 1); err != nil {
			return nil, err
		}
		march.Info.ArriveMs = e.sixCampNowMS() + max(int64(1), (march.Info.ArriveMs-e.sixCampNowMS())/2)
		march.Info.StartMs = e.sixCampNowMS() - (e.sixCampNowMS()-march.Info.StartMs)/2
		march.Info.SpeedUpCount++
		m.SpeedUsed++
	}
	troop.Moving = true
	if err = writePrivate(actor, "six-camp-peak:military", m); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, "six-camp-peak:map", v); err != nil {
		return nil, err
	}
	field := "pathInfo"
	if op == "speedUp" {
		field = "changeInfo"
	}
	return map[string]any{field: march.Info}, nil
}

func peakMoving(v bool) int64 {
	if v {
		return 1
	}
	return 0
}
func (e *Engine) sixCampPeakOtherPaths(v *SixCampPeakMapState, u *UnionRegistry, self int64) []any {
	out := []any{}
	for _, row := range v.Marches {
		g := u.ForRole(row.Info.PlayerID)
		if row.Info.PlayerID != self && g != nil && g.ID == row.UnionID && len(row.Info.PathList) > 1 {
			out = append(out, row.Info)
		}
	}
	return out
}

type SixCampPeakMarchPush struct {
	World                            string
	Period, ViewerID, PlayerID, Kind int64
}

func (p *SixCampPeakMarchPush) SharedAccount() string { return p.World }
func (p *SixCampPeakMarchPush) Refresh(shared *storage.Role) (int, any, error) {
	v, err := readPrivate[*SixCampPeakMapState](shared, "six-camp-peak:map")
	if err != nil {
		return 0, nil, err
	}
	if v == nil || v.Period != p.Period {
		return 0, nil, nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return 0, nil, err
	}
	viewer, owner := u.ForRole(p.ViewerID), u.ForRole(p.PlayerID)
	if viewer == nil || owner == nil || v.Entered[p.ViewerID].Union != viewer.ID || v.Entered[p.PlayerID].Union != owner.ID {
		return 0, nil, nil
	}
	row := v.Marches[sixCampMarchKey(p.PlayerID, p.Kind)]
	if row == nil || row.UnionID != owner.ID {
		return 0, nil, nil
	}
	return 10230002, map[string]any{"changeSoldierList": []any{row.Info}}, nil
}

type SixCampPeakMarchNotice struct {
	Account string
	Data    *SixCampPeakMarchPush
}

func (e *Engine) SixCampPeakMarchNotifications(shared *storage.Role, actorID int64, world string) ([]SixCampPeakMarchNotice, error) {
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	out := []SixCampPeakMarchNotice{}
	for _, row := range v.Marches {
		if row.Info.PlayerID != actorID {
			continue
		}
		for pid, entry := range v.Entered {
			p := &SixCampPeakMarchPush{World: world, Period: v.Period, ViewerID: pid, PlayerID: actorID, Kind: row.Info.SoldierType}
			op, _, er := p.Refresh(shared)
			if er != nil {
				return nil, er
			}
			if op != 0 {
				out = append(out, SixCampPeakMarchNotice{Account: entry.Account, Data: p})
			}
		}
	}
	return out, nil
}
