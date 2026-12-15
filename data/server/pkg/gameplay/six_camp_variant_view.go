package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) SixCampVariantAttributes(actor *storage.Role, id int64) ([]any, error) {
	p, ok := SixCampVariant(id)
	if !ok {
		return nil, Deny("variant view missing")
	}
	st, err := e.sixCampVariantPlayer(actor, id)
	if err != nil {
		return nil, err
	}
	r := &storage.Role{Attributes: map[string]any{}}
	claimed, err := readPrivate[int64](actor, sixCampVariantKey(id, "floor-claimed"))
	if err != nil {
		return nil, err
	}
	maxFloor := int64(0)
	if st.Entered {
		maxFloor = 10000
	}
	r.Set(47147, maxFloor)
	for _, floor := range []int64{10000, 10001, 10002} {
		r.Set(Key(46147, floor), floor == 10000 && claimed == st.Period)
	}
	r.Set(Key(16063, id*10000+1260), st.Merit)
	for k, v := range map[int64]any{26147: st.Camp, 52147: st.AltarLevel, 15147: e.Config.Get("Leader", Get(actor, 5001)).N("leader_age"), 27147: 0, 30147: 1, 21147: st.Reserve, 25147: st.Capacity, 22147: st.Last, 2147: st.SyncCD, 53147: e.Sec() >= st.Period+10*3600, 54147: st.BorrowClaimed} {
		r.Set(k, v)
	}
	home := int64(0)
	if st.Camp > 0 {
		home, err = e.sixCampVariantHome(p, st.Camp)
		if err != nil {
			return nil, err
		}
	}
	for id, camp := range st.TileCamps {
		r.Set(Key(38147, id), camp)
		r.Set(Key(41147, id), false)
	}
	for _, row := range e.Config.Tables["SoldierType"] {
		k := row.N("tid")
		t := st.Troops[k]
		if t == nil {
			t = &SixCampVariantTroop{Tile: home}
		}
		moving := int64(0)
		if t.Path != nil {
			moving = 1
		}
		for key, v := range map[int64]any{Key(19147, k): t.Count, Key(20147, k): t.Tid, Key(23147, k): t.Max, Key(44147, k): t.Tile, Key(37147, k): moving, Key(31147, k): false, Key(32147, k): false} {
			r.Set(key, v)
		}
	}
	for id, claimed := range st.FlyClaimed {
		r.Set(Key(62147, id), claimed)
	}
	prefs, err := readPrivate[map[int64]int64](actor, sixCampVariantKey(id, "display"))
	if err != nil {
		return nil, err
	}
	if prefs[0] == st.Period {
		for k, v := range prefs {
			if k != 0 {
				r.Set(k, v)
			}
		}
	}
	return r.Snapshot()
}
func (e *Engine) sixCampVariantTiles(g *SixCampVariantGroup, p SixCampVariantProfile, op string, args gameconfig.Row) (any, error) {
	ids := args.A("tileList")
	if op != "tileTeamCount" {
		ids = []any{args.N("tileTid")}
	}
	if len(ids) < 1 || len(ids) > 500 {
		return nil, Deny("invalid variant tile list")
	}
	counts := []any{}
	var out any
	for _, raw := range ids {
		id, err := e.sixCampVariantCanonical(p, gameconfig.Number(raw))
		if err != nil {
			return nil, err
		}
		t, err := e.sixCampVariantTile(g, p, id)
		if err != nil {
			return nil, err
		}
		counts = append(counts, map[string]any{"tileTid": id, "atkCount": 0, "defCount": 0})
		out = map[string]any{"tileTid": id, "camp": t.Camp, "wallHp": t.Guard, "defenderCount": int64(0), "occupierPlayerId": int64(-1), "occupierCity": int64(0), "buffTid": int64(0), "attackerList": []any{}, "defenderList": []any{}, "npcList": []any{}, "laseNpcRecoverTime": int64(0), "inFight": false}
	}
	if op == "tileTeamCount" {
		return map[string]any{"countList": counts}, nil
	}
	return out, nil
}
