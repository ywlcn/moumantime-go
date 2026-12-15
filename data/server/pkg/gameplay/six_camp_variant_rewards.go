package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) sixCampVariantRank(v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, altar bool) []any {
	values := map[int64]int64{}
	for id, r := range v.Unions {
		if r.Group == g.Group {
			values[id] = 0
		}
	}
	if altar && g.AltarDone {
		for id, n := range g.AltarLevels {
			values[id] = n
		}
	} else if altar {
		for tid, t := range g.Tiles {
			if e.Config.Get("SixCampTile", tid).N("type") != 12 {
				continue
			}
			for id, r := range v.Unions {
				if r.Group == g.Group && r.Camp == t.Camp {
					values[id]++
					break
				}
			}
		}
	} else {
		for id, n := range g.Arrows {
			values[id] = n
		}
	}
	ids := []int64{}
	for id := range values {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if values[ids[i]] != values[ids[j]] {
			return values[ids[i]] > values[ids[j]]
		}
		return ids[i] < ids[j]
	})
	rows := []any{}
	for _, id := range ids {
		rows = append(rows, map[string]any{"unionId": id, "value": values[id]})
	}
	return rows
}
func (e *Engine) sixCampVariantRewards(v *SixCampVariantWorld, g *SixCampVariantGroup, p SixCampVariantProfile, st *SixCampVariantPlayer, actor *storage.Role, op string, args gameconfig.Row) (any, error) {
	switch op {
	case "getBorrowInfo":
		if p.Map != 3 {
			return nil, Deny("borrow requires red cliff")
		}
		return map[string]any{"borrowInfoList": e.sixCampVariantRank(v, g, p, false)}, nil
	case "getSacrificeRank":
		if p.Map != 3 {
			return nil, Deny("sacrifice requires red cliff")
		}
		return map[string]any{"rankList": e.sixCampVariantRank(v, g, p, true)}, nil
	case "getBorrowReward":
		if p.Map != 3 || e.Sec() < v.Period+10*3600 || e.Sec() >= v.Period+168*3600 || st.EntryAt >= v.Period+10*3600 || st.BorrowClaimed || g.Arrows[st.Union] < 1 {
			return nil, Deny("borrow reward qualification unavailable")
		}
		var rank int64
		for i, raw := range e.sixCampVariantRank(v, g, p, false) {
			if gameconfig.Row(raw.(map[string]any)).N("unionId") == st.Union {
				rank = int64(i + 1)
				break
			}
		}
		award := NewAward()
		err := e.Grant(actor, award, 101000, specialFixedReward("SixBorrow"))
		if err != nil {
			return nil, err
		}
		st.BorrowClaimed = true
		return map[string]any{"awardData": award, "rank": rank, "value": g.Arrows[st.Union]}, nil
	case "getFlyReward":
		allDefeated := len(g.Fly) == 2
		for _, f := range g.Fly {
			allDefeated = allDefeated && f.KillMS > 0
		}
		if p.Map != 4 || (!allDefeated && e.Sec() < v.Period+12*3600) || e.Sec() >= v.Period+168*3600 || st.EntryAt >= v.Period+12*3600 {
			return nil, Deny("fly reward phase or membership")
		}
		ids := []int64{}
		for id, f := range g.Fly {
			if f.KillMS > 0 && f.Union == st.Union && !st.FlyClaimed[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, Deny("fly reward actual defeat required")
		}
		award := NewAward()
		err := e.Grant(actor, award, 101000, int64(len(ids))*specialFixedReward("SixFly"))
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			st.FlyClaimed[id] = true
		}
		return award, nil
	case "guanDuBackHome":
		if p.Map != 5 || !e.sixCampVariantFight(v.Period) {
			return nil, Deny("guan du pursuit phase")
		}
		// Only the actual bloc that owns the native imperial city may pursue.
		winner := int64(0)
		for tid, t := range g.Tiles {
			if e.Config.Get("SixCampTile", tid).N("type") == 20 && t.Camp > 0 {
				winner = e.Config.Get("SixCampType", t.Camp).N("bloc")
				break
			}
		}
		if winner == 0 || winner != e.Config.Get("SixCampType", st.Camp).N("bloc") {
			return nil, Deny("guan du imperial victory required")
		}
		rows, err := sixCampVariantArgsRows(args, "backHomeList", len(e.Config.Tables["SoldierType"]))
		if err != nil {
			return nil, err
		}
		var count int64
		for _, r := range rows {
			k, n := r.N("soldierType"), r.N("count")
			t := st.Troops[k]
			if t == nil || t.Path != nil || n > t.Count || Get(actor, Key(2021, k)) != t.Tid {
				return nil, Deny("guan du troops not owned or available")
			}
			count += n
		}
		if count < 1 || count > 900719925474099 || st.HuntCount > 900719925474099-count {
			return nil, Deny("guan du pursuit count")
		}
		item := e.Config.Get("Item", 139002)
		if item == nil || item.N("type") != 5 || item.N("effect") != 0 {
			return nil, Deny("guan du merit config missing")
		}
		gain := count * 10
		for _, k := range []int64{Key(13005, 139002), Key(2005, 139002)} {
			if Get(actor, k) > 9007199254740991-gain {
				return nil, Deny("guan du merit overflow")
			}
		}
		for _, r := range rows {
			st.Troops[r.N("soldierType")].Count -= r.N("count")
		}
		st.HuntCount += count
		for _, k := range []int64{Key(13005, 139002), Key(2005, 139002)} {
			actor.Set(k, Get(actor, k)+gain)
		}
		return map[string]any{"score": gain}, nil
	}
	return nil, Deny("variant operation pending implementation")
}
