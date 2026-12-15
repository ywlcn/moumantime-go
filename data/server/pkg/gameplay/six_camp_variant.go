package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// These local instances retain native map and camp identities. They never read
// ordinary/peak military state, membership, qualification, or reward receipts.
type SixCampVariantProfile struct {
	ID, Kind, Map, Module int64
	Name                  string
}

func SixCampVariant(id int64) (SixCampVariantProfile, bool) {
	switch id {
	case 859:
		return SixCampVariantProfile{859, 230, 3, 6126, "赤壁之战"}, true
	case 860:
		return SixCampVariantProfile{860, 260, 4, 6200, "讨董之战"}, true
	case 861:
		return SixCampVariantProfile{861, 264, 5, 8016, "官渡之战"}, true
	}
	return SixCampVariantProfile{}, false
}

type SixCampVariantTile struct{ Camp, Guard, HeldAt int64 }
type SixCampVariantFly struct{ Tile, Union, Killer, KillMS, Guard int64 }
type SixCampVariantGroup struct {
	AltarDone    bool
	AltarLevels  map[int64]int64
	Tiles        map[int64]*SixCampVariantTile
	Arrows       map[int64]int64
	Contributors map[int64]int64
	Fly          map[int64]*SixCampVariantFly
	Group, Clock int64
}
type SixCampVariantWorld struct {
	Players          map[int64]*SixCampVariantPlayer
	Period, NextRank int64
	Unions           map[int64]*SixCampRegistration
	Groups           map[int64]*SixCampVariantGroup
}
type SixCampVariantTroop struct {
	Tid, Count, Max, Tile int64
	Path                  *SixCampPathInfo
}
type SixCampVariantPlayer struct {
	AltarLevel                                                                                        int64
	Period, Union, Camp, Group, Reserve, Capacity, Last, Remainder, SyncCD, Merit, HuntCount, EntryAt int64
	Entered, BorrowClaimed                                                                            bool
	Troops                                                                                            map[int64]*SixCampVariantTroop
	TileCamps                                                                                         map[int64]int64
	FlyClaimed                                                                                        map[int64]bool
}

func sixCampVariantKey(id int64, part string) string {
	return fmt.Sprintf("six-camp-variant:%d:%s", id, part)
}

// Schedule previews are available before battlefield entry. Count actual
// registered, non-empty guilds; never create an entry or a promotion receipt.
func (e *Engine) SixCampVariantFloorCounts(shared, actor *storage.Role, id int64) (any, error) {
	p, ok := SixCampVariant(id)
	if !ok || Get(actor, Key(2004, p.Module)) == 0 {
		return nil, Deny("six camp variant locked")
	}
	v, u, err := e.sixCampVariantWorld(shared, p)
	if err != nil {
		return nil, err
	}
	count := int64(0)
	for uid := range v.Unions {
		if guild := u.Guilds[uid]; guild != nil && len(guild.Members) > 0 {
			count++
		}
	}
	return map[string]any{"floorNumInfoList": []any{
		map[string]any{"floor": int64(10000), "unionNum": count},
		map[string]any{"floor": int64(10001), "unionNum": int64(0)},
		map[string]any{"floor": int64(10002), "unionNum": int64(0)},
	}}, nil
}

func (e *Engine) sixCampVariantPlayer(actor *storage.Role, id int64) (*SixCampVariantPlayer, error) {
	start, _, _ := e.activityPeriod()
	st, err := readPrivate[*SixCampVariantPlayer](actor, sixCampVariantKey(id, "player"))
	if err != nil {
		return nil, err
	}
	if st == nil || st.Period != start {
		st = &SixCampVariantPlayer{Period: start, Last: e.Sec()}
	}
	if st.Troops == nil {
		st.Troops = map[int64]*SixCampVariantTroop{}
	}
	if st.FlyClaimed == nil {
		st.FlyClaimed = map[int64]bool{}
	}
	if st.Reserve < 0 || st.Capacity < st.Reserve || st.Merit < 0 {
		return nil, fmt.Errorf("invalid variant reserves")
	}
	for _, t := range st.Troops {
		if t == nil || t.Count < 0 || t.Count > t.Max {
			return nil, fmt.Errorf("invalid variant troops")
		}
	}
	return st, nil
}
func (e *Engine) sixCampVariantWorld(shared *storage.Role, p SixCampVariantProfile) (*SixCampVariantWorld, *UnionRegistry, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, nil, err
	}
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampVariantWorld](shared, sixCampVariantKey(p.ID, "world"))
	if err != nil {
		return nil, nil, err
	}
	if v == nil || v.Period != start {
		v = &SixCampVariantWorld{Period: start}
	}
	if v.Unions == nil {
		v.Unions = map[int64]*SixCampRegistration{}
	}
	if v.Groups == nil {
		v.Groups = map[int64]*SixCampVariantGroup{}
	}
	if v.Players == nil {
		v.Players = map[int64]*SixCampVariantPlayer{}
	}
	ids := []int64{}
	for id, g := range u.Guilds {
		if len(g.Members) > 0 && v.Unions[id] == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		v.NextRank++
		rank := v.NextRank
		v.Unions[id] = &SixCampRegistration{UnionID: id, Rank: rank, Group: (rank-1)/6 + 1, Camp: (p.Map-1)*100 + (rank-1)%6 + 1}
	}
	return v, u, nil
}
func (e *Engine) sixCampVariantCanonical(p SixCampVariantProfile, id int64) (int64, error) {
	row := e.Config.Get("SixCampTile", id)
	if row == nil || row.N("mapType") != p.Map {
		return 0, Deny("variant tile not on map")
	}
	if city := row.N("city"); city > 0 {
		for _, r := range e.Config.Tables["SixCampTile"] {
			if r.N("mapType") == p.Map && r.N("city") == city && r.N("tid") < id {
				id = r.N("tid")
			}
		}
	}
	return id, nil
}
func (e *Engine) sixCampVariantHome(p SixCampVariantProfile, camp int64) (int64, error) {
	c := e.Config.Get("SixCampType", camp)
	if c == nil || c.N("mapType") != p.Map {
		return 0, Deny("variant camp missing")
	}
	var id int64
	for _, r := range e.Config.Tables["SixCampTile"] {
		if r.N("mapType") == p.Map && r.N("city") == c.N("city") && (id == 0 || r.N("tid") < id) {
			id = r.N("tid")
		}
	}
	if id == 0 {
		return 0, Deny("variant home missing")
	}
	return id, nil
}
func (e *Engine) SixCampVariantMain(id int64) any {
	p, ok := SixCampVariant(id)
	if !ok {
		return nil
	}
	start, _, show := e.activityPeriod()
	return map[string]any{"activityId": id, "type": p.Kind, "childType": 1, "serverId": e.ServerID(), "beginShowTime": start * 1000, "beginTime": start * 1000, "endTime": (start + 144*3600) * 1000, "endShowTime": show * 1000, "settleEndTime": (start + 144*3600) * 1000, "name": p.Name, "sort": p.Map + 21, "round": 1, "matchRank": 1}
}
func sixCampVariantArgsRows(args gameconfig.Row, key string, maxRows int) ([]gameconfig.Row, error) {
	list := args.A(key)
	if len(list) == 0 || len(list) > maxRows {
		return nil, Deny("invalid variant troop rows")
	}
	rows := []gameconfig.Row{}
	seen := map[int64]bool{}
	for _, raw := range list {
		x, ok := raw.(map[string]any)
		if !ok || len(x) != 2 {
			return nil, Deny("invalid variant troop row")
		}
		r := gameconfig.Row(x)
		k, n := r.N("soldierType"), r.N("count")
		if k < 1 || n < 0 || n > 9007199254740991 || seen[k] {
			return nil, Deny("invalid variant troop count")
		}
		seen[k] = true
		rows = append(rows, r)
	}
	return rows, nil
}
