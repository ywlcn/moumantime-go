package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampPreTeam struct{ Union, Tile int64 }

func (e *Engine) sixCampPreTeams(shared *storage.Role) (map[string]SixCampPreTeam, string, error) {
	start, _, _ := e.activityPeriod()
	key := fmt.Sprintf("six-camp:pre-teams:%d", start)
	v, err := readPrivate[map[string]SixCampPreTeam](shared, key)
	if v == nil {
		v = map[string]SixCampPreTeam{}
	}
	return v, key, err
}

// Join an actual stationary defending army to the priority interception queue.
// Repeated requests set the same state and never manufacture soldiers or score.
func (e *Engine) SixCampSetPre(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, Deny("six camp entry required")
	}
	kind := args.N("soldierType")
	if e.Config.Get("SoldierType", kind) == nil {
		return nil, Deny("invalid six camp soldier type")
	}
	pre, key, err := e.sixCampPreTeams(shared)
	if err != nil {
		return nil, err
	}
	id := sixCampMarchKey(actor.ID, kind)
	if args.B("quit") {
		delete(pre, id)
	} else {
		if Get(actor, Key(19147, kind)) <= 0 || Get(actor, Key(37147, kind)) != 0 {
			return nil, Deny("stationary six camp soldiers required")
		}
		tile, _, _, er := e.sixCampTileState(shared, actor, Get(actor, Key(44147, kind)))
		if er != nil {
			return nil, er
		}
		city := e.Config.Get("SixCampTile", tile.Tile).N("city")
		if tile.Camp != v.Unions[g.ID].Camp || city == 0 || tile.WallHP <= 0 {
			return nil, Deny("owned six camp city required")
		}
		if city == e.Config.Get("SixCampType", v.Unions[g.ID].Camp).N("city") && Get(actor, Key(19147, kind)) <= 1 {
			return nil, Deny("six camp home troop minimum")
		}
		pre[id] = SixCampPreTeam{Union: g.ID, Tile: tile.Tile}
	}
	if err = writePrivate(shared, key, pre); err != nil {
		return nil, err
	}
	marches, err := e.sixCampMarches(shared)
	if err != nil {
		return nil, err
	}
	if marches.Rows[id] == nil {
		marches.Rows[id] = &SixCampMarch{Account: actor.Account, UnionID: g.ID, Group: v.Unions[g.ID].Group, Period: v.Period, Info: SixCampPathInfo{PlayerID: actor.ID, SoldierType: kind, CurTile: Get(actor, Key(44147, kind)), PathList: []int64{}}}
	}
	marches.Rows[id].Info.PreTeam = !args.B("quit")
	if err = e.saveSixCampMarches(shared, marches); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (e *Engine) sixCampSyncPreTeams(shared *storage.Role, players map[string]*storage.Role, marches *SixCampMarches) error {
	pre, key, err := e.sixCampPreTeams(shared)
	if err != nil {
		return err
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return err
	}
	for _, p := range players {
		g := u.ForRole(p.ID)
		for _, kind := range e.Config.Tables["SoldierType"] {
			k := kind.N("tid")
			id := sixCampMarchKey(p.ID, k)
			entry, active := pre[id]
			if active {
				at, er := e.sixCampCanonicalTile(Get(p, Key(44147, k)))
				valid := er == nil && at == entry.Tile && g != nil && g.ID == entry.Union && v.EnteredUnion[p.ID] == g.ID && Get(p, Key(19147, k)) > 0 && Get(p, Key(37147, k)) == 0
				if valid {
					tile, _, _, er := e.sixCampTileState(shared, p, at)
					if er != nil {
						return er
					}
					valid = v.Unions[g.ID] != nil && tile.Camp == v.Unions[g.ID].Camp && tile.WallHP > 0
				}
				if !valid {
					delete(pre, id)
					active = false
				}
			}
			if row := marches.Rows[id]; row != nil {
				row.Info.PreTeam = active
			}
		}
	}
	return writePrivate(shared, key, pre)
}
