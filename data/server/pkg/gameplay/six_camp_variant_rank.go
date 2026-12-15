package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func sixCampVariantRankConfigs(id int64) []any {
	out := []any{}
	for _, kind := range []int64{1, 2} {
		title := "军功排行"
		if kind == 2 {
			title = "联盟军功"
		}
		for i, t := range sixCampCatalog.RankTiers {
			out = append(out, map[string]any{"activityId": id, "id": kind*100 + int64(i+1), "type": kind, "title": title, "desc": "", "rewards": sixCampCatalogRewards(t.Rewards), "masterRewards": "", "params": fmt.Sprintf("%d|%d|0|0", t.Min, t.Max), "matchLevel": 1})
		}
	}
	return out
}

func (e *Engine) sixCampVariantRanks(shared, actor *storage.Role, players map[string]*storage.Role, id int64) (*SixCampPeakFinalRanks, error) {
	profile, ok := SixCampVariant(id)
	if !ok || Get(actor, Key(2004, profile.Module)) == 0 {
		return nil, Deny("variant rank locked")
	}
	world, unions, err := e.sixCampVariantWorld(shared, profile)
	if err != nil {
		return nil, err
	}
	own := world.Players[actor.ID]
	if own == nil || !own.Entered || own.Period != world.Period {
		return &SixCampPeakFinalRanks{Period: world.Period, Personal: []SixCampPeakRankRow{}, Union: []SixCampPeakRankRow{}, Participants: map[int64]int64{}}, nil
	}
	key := sixCampVariantKey(id, fmt.Sprintf("final-ranks:%d", own.Group))
	final, err := readPrivate[*SixCampPeakFinalRanks](shared, key)
	if err != nil {
		return nil, err
	}
	if final != nil && final.Period == world.Period {
		return final, nil
	}
	group, err := e.sixCampVariantGroup(world, profile, own.Group)
	if err != nil {
		return nil, err
	}
	if err = e.sixCampVariantMarch(shared, world, group, profile, own.Group, unions); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, sixCampVariantKey(id, "world"), world); err != nil {
		return nil, err
	}
	final = &SixCampPeakFinalRanks{Period: world.Period, Personal: []SixCampPeakRankRow{}, Union: []SixCampPeakRankRow{}, Participants: map[int64]int64{}}
	sums := map[int64]int64{}
	for pid, st := range world.Players {
		if !st.Entered || st.Period != world.Period || st.Group != own.Group || st.EntryAt >= world.Period+24*3600 {
			continue
		}
		guild := unions.Guilds[st.Union]
		if guild == nil {
			continue
		}
		member, ok := guild.Members[pid]
		if !ok {
			continue
		}
		r := players[member.Account]
		if r == nil || r.ID != pid {
			return nil, ErrUnionParticipants
		}
		if st.Merit < 0 || st.Merit > 9007199254740991-sums[st.Union] {
			return nil, Deny("variant score overflow")
		}
		sums[st.Union] += st.Merit
		final.Participants[pid] = st.Union
		final.Personal = append(final.Personal, SixCampPeakRankRow{ID: pid, Score: st.Merit, Data: map[string]any{"playerId": pid, "value": strconv.FormatInt(st.Merit, 10)}})
	}
	for uid, score := range sums {
		guild := unions.Guilds[uid]
		leader := players[guild.Members[guild.Leader].Account]
		if leader == nil || leader.ID != guild.Leader {
			return nil, ErrUnionParticipants
		}
		name, _ := leader.Attributes["7001"].(string)
		final.Union = append(final.Union, SixCampPeakRankRow{ID: uid, Score: score, Data: map[string]any{"baseData": map[string]any{"unionId": uid, "serverId": Get(leader, 1061), "flag": guild.Flag, "trophies": []any{}, "medalType": []any{}}, "masterId": guild.Leader, "masterName": name, "fightValue": int64(0), "score": score, "value": strconv.FormatInt(score, 10)}})
	}
	for _, rows := range [][]SixCampPeakRankRow{final.Personal, final.Union} {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Score == rows[j].Score {
				return rows[i].ID < rows[j].ID
			}
			return rows[i].Score > rows[j].Score
		})
		for i := range rows {
			rows[i].Data["rank"] = int64(i + 1)
		}
	}
	// Combat is closed at hour24; keep award standings stable throughout review and settlement.
	if e.Sec() >= world.Period+24*3600 {
		if err = writePrivate(shared, key, final); err != nil {
			return nil, err
		}
	}
	return final, nil
}

func (e *Engine) SixCampVariantActivityRankList(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (*ActivityRankListResult, error) {
	id, kind := args.N("activityId"), args.N("rankType")
	profile, ok := SixCampVariant(id)
	if !ok || (kind != 1 && kind != 2) || args.N("bigRankType") != profile.Kind {
		return nil, Deny("variant rank partition unavailable")
	}
	ranks, err := e.sixCampVariantRanks(shared, actor, players, id)
	if err != nil {
		return nil, err
	}
	mine, rows := actor.ID, ranks.Personal
	if kind == 2 {
		mine, rows = ranks.Participants[actor.ID], ranks.Union
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, row := range rows {
		if i < 100 {
			list = append(list, row.Data)
		}
		if row.ID == mine {
			out.RankMsg.MyRank = int64(i + 1)
			out.RankMsg.MyValue = strconv.FormatInt(row.Score, 10)
			raw, err := json.Marshal(row.Data)
			if err != nil {
				return nil, err
			}
			out.RankMsg.MyRankMsg = string(raw)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(raw)
	return out, nil
}

func (e *Engine) SixCampVariantRankReward(shared, actor *storage.Role, players map[string]*storage.Role, id, kind int64, claim bool) (any, error) {
	profile, ok := SixCampVariant(id)
	if !ok {
		return nil, Deny("variant rank unknown")
	}
	list, err := e.SixCampVariantActivityRankList(shared, actor, players, gameconfig.Row{"activityId": id, "rankType": kind, "bigRankType": profile.Kind})
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	key := sixCampVariantKey(id, fmt.Sprintf("rank-receipt:%d", kind))
	receipt, err := readPrivate[*SixCampPeakRankReceipt](actor, key)
	if err != nil {
		return nil, err
	}
	if receipt != nil && (receipt.PlayerID != actor.ID || receipt.Account != actor.Account || receipt.RankType != kind) {
		return nil, fmt.Errorf("variant rank receipt identity mismatch")
	}
	claimed := receipt != nil && receipt.Period == start
	rank := list.RankMsg.MyRank
	score, err := strconv.ParseInt(list.RankMsg.MyValue, 10, 64)
	if err != nil {
		return nil, err
	}
	var prizes []ActivityPrize
	for _, tier := range sixCampCatalog.RankTiers {
		if score > 0 && rank >= tier.Min && rank <= tier.Max {
			prizes = tier.Rewards
			break
		}
	}
	if !claim {
		if len(prizes) == 0 {
			rank = 0
		}
		actor.Set(Key(2017, id*10000+kind), claimed)
		return map[string]any{"myRank": rank, "myValue": list.RankMsg.MyValue, "reward": claimed, "param": ""}, nil
	}
	if claimed || len(prizes) == 0 || e.Sec() < start+144*3600 || e.Sec() >= start+168*3600 {
		return nil, Deny("variant rank reward unavailable")
	}
	award := NewAward()
	if err = e.grantActivitySlots(actor, award, sixCampCatalogSlots(prizes), nil, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, key, &SixCampPeakRankReceipt{Period: start, PlayerID: actor.ID, Account: actor.Account, RankType: kind, Rank: rank}); err != nil {
		return nil, err
	}
	actor.Set(Key(2017, id*10000+kind), true)
	return map[string]any{"awardData": award, "myRank": rank}, nil
}
