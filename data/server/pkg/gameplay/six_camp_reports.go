package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type SixCampReportBook struct {
	Personal map[int64][]map[string]any
	Cities   map[int64][]map[string]any
}

func (e *Engine) sixCampReportBook(shared *storage.Role) (*SixCampReportBook, string, error) {
	start, _, _ := e.activityPeriod()
	key := fmt.Sprintf("six-camp:reports:%d", start)
	book, err := readPrivate[*SixCampReportBook](shared, key)
	if err != nil {
		return nil, key, err
	}
	if book == nil {
		book = &SixCampReportBook{}
	}
	if book.Personal == nil {
		book.Personal = map[int64][]map[string]any{}
	}
	if book.Cities == nil {
		book.Cities = map[int64][]map[string]any{}
	}
	return book, key, nil
}
func (e *Engine) sixCampAppendPersonal(shared *storage.Role, roleID int64, report map[string]any) error {
	book, key, err := e.sixCampReportBook(shared)
	if err != nil {
		return err
	}
	list := append(book.Personal[roleID], report)
	if len(list) > 50 {
		list = list[len(list)-50:]
	}
	book.Personal[roleID] = list
	return writePrivate(shared, key, book)
}
func (e *Engine) sixCampAppendCity(shared *storage.Role, unionID int64, report map[string]any) error {
	if unionID <= 0 {
		return nil
	}
	book, key, err := e.sixCampReportBook(shared)
	if err != nil {
		return err
	}
	list := append(book.Cities[unionID], report)
	if len(list) > 50 {
		list = list[len(list)-50:]
	}
	book.Cities[unionID] = list
	return writePrivate(shared, key, book)
}
func (e *Engine) SixCampReports(shared, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, Deny("six camp current entry required")
	}
	book, _, err := e.sixCampReportBook(shared)
	if err != nil {
		return nil, err
	}
	switch op {
	case "getSelfReport":
		list := book.Personal[actor.ID]
		if list == nil {
			list = []map[string]any{}
		}
		return map[string]any{"reportList": list}, nil
	case "getCityReport":
		list := book.Cities[g.ID]
		if list == nil {
			list = []map[string]any{}
		}
		return map[string]any{"cityReportList": list}, nil
	}
	return nil, Deny("unknown six camp report")
}
func (e *Engine) SixCampCanBackHome() bool {
	start, _, _ := e.activityPeriod()
	h := e.Sec() - start
	return h >= 2*3600 && h < 40*3600 || h >= 50*3600 && h < 88*3600 || h >= 98*3600 && h < 136*3600
}

// Unification is a persistent map condition, not a fight-time flag. Local rule:
// every configured city on map 1 belongs to the actor's registered camp.
func (e *Engine) SixCampHasUnifiedMap(shared, actor *storage.Role) (bool, error) {
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return false, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.Unions[g.ID] == nil || v.EnteredUnion[actor.ID] != g.ID {
		return false, nil
	}
	camp := v.Unions[g.ID].Camp
	unifiedCamp, er := readPrivate[int64](shared, fmt.Sprintf("six-camp:unified:%d:%d", v.Period, v.Unions[g.ID].Group))
	if er != nil {
		return false, er
	}
	if unifiedCamp > 0 {
		return unifiedCamp == camp, nil
	}
	seen := map[int64]bool{}
	for _, tile := range e.Config.Tables["SixCampTile"] {
		if tile.N("mapType") != 1 || tile.N("city") <= 0 || seen[tile.N("city")] {
			continue
		}
		seen[tile.N("city")] = true
		state, _, _, er := e.sixCampTileState(shared, actor, tile.N("tid"))
		if er != nil {
			return false, er
		}
		if state.Camp != camp {
			return false, nil
		}
	}
	return len(seen) > 0, nil
}
func (e *Engine) SixCampBackHome(shared, actor *storage.Role, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 || !e.SixCampCanBackHome() {
		return nil, Deny("six camp demobilization unavailable")
	}
	unified, checkErr := e.SixCampHasUnifiedMap(shared, actor)
	if checkErr != nil {
		return nil, checkErr
	}
	if !unified {
		return nil, Deny("six camp map has not been unified")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil || v.EnteredUnion[actor.ID] != g.ID {
		return nil, Deny("six camp map entry required")
	}
	var count int64
	city := e.Config.Get("SixCampType", Get(actor, 26147)).N("city")
	for _, kind := range e.Config.Tables["SoldierType"] {
		k := kind.N("tid")
		n := Get(actor, Key(19147, k))
		if n == 0 {
			continue
		}
		if n < 0 || count > 9007199254740991-n {
			return nil, Deny("six camp troop overflow")
		}
		if Get(actor, Key(37147, k)) != 0 || e.Config.Get("SixCampTile", Get(actor, Key(44147, k))).N("city") != city {
			return nil, Deny("six camp troops must be idle at home")
		}
		count += n
	}
	if count <= 0 {
		return nil, Deny("six camp no soldiers to demobilize")
	}
	if err = e.sixCampGrantScore(actor, count); err != nil {
		return nil, err
	}
	for _, kind := range e.Config.Tables["SoldierType"] {
		actor.Set(Key(19147, kind.N("tid")), 0)
	}
	return map[string]any{"score": count}, nil
}

func sixCampReportLoss(actor *storage.Role, kind, pre, loss, total int64) map[string]any {
	return map[string]any{"playerId": actor.ID, "soldierType": kind, "soldierTid": Get(actor, Key(20147, kind)), "preCount": pre, "lossCount": loss, "totalCount": total}
}
