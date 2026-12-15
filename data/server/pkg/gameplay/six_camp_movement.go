package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"time"
)

func (e *Engine) sixCampNowMS() int64 {
	if e.Now != nil {
		return e.Now().UnixMilli()
	}
	return time.Now().UnixMilli()
}

type SixCampPathInfo struct {
	PlayerID     int64   `json:"playerId" msgpack:"playerId"`
	SoldierType  int64   `json:"soldierType" msgpack:"soldierType"`
	CurTile      int64   `json:"curTile" msgpack:"curTile"`
	StartMs      int64   `json:"startMs" msgpack:"startMs"`
	ArriveMs     int64   `json:"arriveMs" msgpack:"arriveMs"`
	PathList     []int64 `json:"pathList" msgpack:"pathList"`
	SpeedUpCount int64   `json:"speedUpCount" msgpack:"speedUpCount"`
	PreTile      int64   `json:"preTile" msgpack:"preTile"`
	PreTeam      bool    `json:"preTeam" msgpack:"preTeam"`
}
type SixCampMarch struct {
	Account                string
	UnionID, Group, Period int64
	Info                   SixCampPathInfo
}
type SixCampMarches struct{ Rows map[string]*SixCampMarch }

func sixCampMarchKey(id, kind int64) string { return fmt.Sprintf("%d:%d", id, kind) }
func (e *Engine) sixCampMarches(shared *storage.Role) (*SixCampMarches, error) {
	start, _, _ := e.activityPeriod()
	m, err := readPrivate[*SixCampMarches](shared, fmt.Sprintf("six-camp:marches:%d", start))
	if err != nil {
		return nil, err
	}
	if m == nil {
		m = &SixCampMarches{Rows: map[string]*SixCampMarch{}}
	}
	if m.Rows == nil {
		m.Rows = map[string]*SixCampMarch{}
	}
	return m, nil
}
func (e *Engine) saveSixCampMarches(shared *storage.Role, m *SixCampMarches) error {
	start, _, _ := e.activityPeriod()
	return writePrivate(shared, fmt.Sprintf("six-camp:marches:%d", start), m)
}
func (e *Engine) sixCampStepMs(tile, speed int64) int64 {
	row := e.Config.Get("SixCampTile", tile)
	return max(int64(1), e.Config.Get("SixCampTileType", row.N("type")).N("duration")*1000/(int64(1)<<speed))
}
func (e *Engine) SixCampMarchSync(shared, actor *storage.Role) error {
	m, err := e.sixCampMarches(shared)
	if err != nil {
		return err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	prior, err := readPrivate[*SixCampWorld](shared, "six-camp:world")
	if err != nil {
		return err
	}
	changedUnion := g != nil && prior != nil && prior.EnteredUnion[actor.ID] != 0 && prior.EnteredUnion[actor.ID] != g.ID
	if changedUnion {
		for _, kind := range e.Config.Tables["SoldierType"] {
			k := kind.N("tid")
			actor.Set(Key(44147, k), 0)
			actor.Set(Key(37147, k), 0)
		}
		if err = e.SixCampRepairSoldierHomes(actor); err != nil {
			return err
		}
	}
	for key, march := range m.Rows {
		if march.Info.PlayerID != actor.ID {
			continue
		}
		info := &march.Info
		if g == nil || g.ID != march.UnionID {
			actor.Set(Key(37147, info.SoldierType), 0)
			delete(m.Rows, key)
			continue
		}
		for len(info.PathList) > 1 && e.sixCampNowMS() >= info.ArriveMs {
			info.StartMs = info.ArriveMs
			info.CurTile = info.PathList[1]
			info.PathList = info.PathList[1:]
			actor.Set(Key(44147, info.SoldierType), info.CurTile)
			if len(info.PathList) > 1 {
				info.ArriveMs += e.sixCampStepMs(info.PathList[0], info.SpeedUpCount)
			} else {
				info.ArriveMs = 0
				info.PathList = []int64{}
				actor.Set(Key(37147, info.SoldierType), 0)
			}
		}
	}
	return e.saveSixCampMarches(shared, m)
}
func sixCampNear(a, b gameconfig.Row) bool {
	dx, dy := b.N("x")-a.N("x"), b.N("y")-a.N("y")
	if dy == 0 {
		return dx == 1 || dx == -1
	}
	if dy != 1 && dy != -1 {
		return false
	}
	if a.N("y")%2 == 0 {
		return dx == 0 || dx == -1
	}
	return dx == 0 || dx == 1
}
func (e *Engine) sixCampCheckPath(actor *storage.Role, raw []any) ([]int64, error) {
	if len(raw) < 1 || len(raw) > 500 {
		return nil, Deny("invalid six camp path length")
	}
	out := []int64{}
	seen := map[int64]bool{}
	for i, v := range raw {
		id := gameconfig.Number(v)
		tile := e.Config.Get("SixCampTile", id)
		if tile == nil || tile.N("mapType") != 1 || seen[id] {
			return nil, Deny("invalid six camp tile")
		}
		seen[id] = true
		if i > 0 && !sixCampNear(e.Config.Get("SixCampTile", out[i-1]), tile) {
			return nil, Deny("six camp path is not contiguous")
		}
		// Only the destination may be hostile; the group clock resolves its
		// real garrison at arrival before any later command can run.
		if i < len(raw)-1 && tile.N("ignore_pathFinding") == 0 && Get(actor, Key(38147, id)) != Get(actor, 26147) {
			return nil, Deny("six camp hostile tile requires battle")
		}
		out = append(out, id)
	}
	return out, nil
}
func (e *Engine) SixCampMove(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != SixCampActivityID || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.EnteredUnion[actor.ID] != g.ID || v.Entered[actor.ID] != v.Unions[g.ID].Group {
		return nil, Deny("six camp map entry required")
	}
	if err = e.SixCampMarchSync(shared, actor); err != nil {
		return nil, err
	}
	m, err := e.sixCampMarches(shared)
	if err != nil {
		return nil, err
	}
	kind := args.N("soldierType")
	if Get(actor, Key(19147, kind)) <= 0 || e.Config.Get("Soldier", Get(actor, Key(20147, kind))) == nil {
		return nil, Deny("six camp real soldiers required")
	}
	key := sixCampMarchKey(actor.ID, kind)
	march := m.Rows[key]
	switch op {
	case "move":
		if Get(actor, Key(37147, kind)) != 0 {
			return nil, Deny("six camp team is busy")
		}
		path, er := e.sixCampCheckPath(actor, args.A("pathList"))
		if er != nil {
			return nil, er
		}
		if len(path) < 2 || path[0] != Get(actor, Key(44147, kind)) {
			return nil, Deny("six camp path origin mismatch")
		}
		city := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
		homeRaw := args.A("homePathList")
		// Original findHomePath filters paths of length <= 1. Every source
		// cell is already in the destination city when returning home, so
		// the original request carries an empty homePathList in this case.
		if len(homeRaw) == 0 && e.Config.Get("SixCampTile", path[len(path)-1]).N("city") == city {
			homeRaw = []any{path[len(path)-1]}
		}
		homePath, er := e.sixCampCheckPath(actor, homeRaw)
		if er != nil {
			return nil, er
		}
		if e.Config.Get("SixCampTile", homePath[0]).N("city") != city || homePath[len(homePath)-1] != path[len(path)-1] {
			return nil, Deny("six camp home path mismatch")
		}
		automatic, er := e.sixCampAutomaticGoals(actor, g.ID)
		if er != nil {
			return nil, er
		}
		if e.Config.Get("SixCampTile", path[len(path)-1]).N("city") != city {
			automatic.Targets[kind] = path[len(path)-1]
		}
		automatic.ReadyMS[kind] = 0
		if er = writePrivate(actor, "six-camp:automatic-goals", automatic); er != nil {
			return nil, er
		}
		march = &SixCampMarch{Account: actor.Account, UnionID: g.ID, Group: v.Unions[g.ID].Group, Period: v.Period, Info: SixCampPathInfo{PlayerID: actor.ID, SoldierType: kind, CurTile: path[0], StartMs: e.sixCampNowMS(), ArriveMs: e.sixCampNowMS() + e.sixCampStepMs(path[0], 0), PathList: path}}
		m.Rows[key] = march
		if err = e.sixCampApplyAutoSpeed(actor, march); err != nil {
			return nil, err
		}
		actor.Set(Key(37147, kind), 1)
	case "speedUp":
		if march == nil || len(march.Info.PathList) < 2 || march.Info.SpeedUpCount >= 10 {
			return nil, Deny("six camp no eligible march")
		}
		if err = Spend(actor, 101000, 1); err != nil {
			return nil, err
		}
		march.Info.ArriveMs = e.sixCampNowMS() + max(int64(1), (march.Info.ArriveMs-e.sixCampNowMS())/2)
		march.Info.StartMs = e.sixCampNowMS() - (e.sixCampNowMS()-march.Info.StartMs)/2
		march.Info.SpeedUpCount++
	default:
		return nil, Deny("unsupported six camp march")
	}
	if err = e.saveSixCampMarches(shared, m); err != nil {
		return nil, err
	}
	field := "pathInfo"
	if op == "speedUp" {
		field = "changeInfo"
	}
	return map[string]any{field: march.Info}, nil
}
func (e *Engine) SixCampMapTeams(shared, actor *storage.Role) ([]any, []any, error) {
	m, err := e.sixCampMarches(shared)
	if err != nil {
		return nil, nil, err
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, nil, err
	}
	g := u.ForRole(actor.ID)
	all := []any{}
	mine := []any{}
	if g == nil {
		return all, mine, nil
	}
	keys := []string{}
	for key := range m.Rows {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		row := m.Rows[key]
		owner := u.ForRole(row.Info.PlayerID)
		if owner == nil || owner.ID != row.UnionID || row.Group != v.Unions[g.ID].Group {
			continue
		}
		if row.Info.PlayerID == actor.ID {
			mine = append(mine, row.Info)
		} else if len(row.Info.PathList) > 1 {
			all = append(all, row.Info)
		}
	}
	for _, kind := range e.Config.Tables["SoldierType"] {
		k := kind.N("tid")
		if m.Rows[sixCampMarchKey(actor.ID, k)] == nil && Get(actor, Key(20147, k)) > 0 {
			mine = append(mine, SixCampPathInfo{PlayerID: actor.ID, SoldierType: k, CurTile: Get(actor, Key(44147, k)), PathList: []int64{}})
		}
	}
	return all, mine, nil
}
