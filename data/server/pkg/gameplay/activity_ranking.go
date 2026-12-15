package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

// Trusted payment adapters may record a verified receipt in their existing
// role transaction. No client activity request can create a recharge receipt.
func (e *Engine) RecordActivityRecharge(r *storage.Role, id int64, receipt string, amount int64) error {
	if _, err := e.genericDefinition(r, id); err != nil {
		return err
	}
	if !e.activityOpen() || len(receipt) == 0 || len(receipt) > 128 || amount <= 0 {
		return Deny("invalid activity receipt")
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return err
	}
	if p.Receipts == nil {
		p.Receipts = map[string]int64{}
	}
	if old, ok := p.Receipts[receipt]; ok {
		if old != amount {
			return Deny("receipt amount mismatch")
		}
		return nil
	}
	if len(p.Receipts) >= 500 || p.Recharge > math.MaxInt64-amount {
		return Deny("activity receipt limit")
	}
	p.Receipts[receipt] = amount
	p.Recharge += amount
	return saveActivityProgress(r, id, p)
}

// Standings use each participant's last authoritative score observed during the
// active phase. Once settlement begins Observe no longer changes that score.
func (e *Engine) genericParticipants(actor *storage.Role, roles []*storage.Role, id int64) ([]*storage.Role, map[int64]*ActivityProgress, error) {
	all := append([]*storage.Role{actor}, roles...)
	seen := map[int64]bool{}
	out := []*storage.Role{}
	states := map[int64]*ActivityProgress{}
	period, _, _ := e.activityPeriod()
	for _, r := range all {
		if r == nil || r.ID <= 0 || seen[r.ID] || Get(r, 1061) != Get(actor, 1061) {
			continue
		}
		seen[r.ID] = true
		p, err := readPrivate[*ActivityProgress](r, fmt.Sprintf("activity:%d", id))
		if err != nil {
			return nil, nil, err
		}
		if p == nil || p.Period != period || !p.Joined {
			continue
		}
		out = append(out, r)
		states[r.ID] = p
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := states[out[i].ID].Score, states[out[j].ID].Score
		if a == b {
			return out[i].ID < out[j].ID
		}
		return a > b
	})
	return out, states, nil
}

func (e *Engine) GenericActivityQuery(r *storage.Role, roles []*storage.Role, id int64, op string, args map[string]any) (any, error) {
	if id == RocketActivityID && (op == "getRank" || op == "rankState" || op == "getRankReward" || op == "getCommonRankReward") {
		return e.RocketRank(r, roles, op, args)
	}
	if id == SonOfGodsActivityID && (op == "getRank" || op == "rankState" || op == "getRankReward" || op == "getCommonRankReward") {
		return e.SonOfGodsRank(r, roles, op, args)
	}
	d, err := e.genericDefinition(r, id)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, id)
	if err != nil {
		return nil, err
	}
	players, states, err := e.genericParticipants(r, roles, id)
	if err != nil {
		return nil, err
	}
	// Only activity 802 defines the legacy union-recharge headcount objective.
	// Other activities own their Type 1 progress (draws, morale, levels, etc.).
	if id == 802 && e.activityOpen() && p.Union > 0 {
		count := int64(0)
		for _, x := range players {
			xp := states[x.ID]
			if xp.Union == p.Union && xp.Recharge > 0 {
				count++
			}
		}
		for _, c := range d.Conditions {
			if c.Type == 1 {
				p.Progress[c.ID] = count
			}
		}
		if err = saveActivityProgress(r, id, p); err != nil {
			return nil, err
		}
	}
	list := []RankRow{}
	myRank := int64(0)
	for _, x := range players {
		score := states[x.ID].Score
		if score <= 0 {
			continue
		}
		row := RankRow{ID: x.ID, Score: score, Rank: int64(len(list) + 1), Param: "0000"}
		list = append(list, row)
		if x.ID == r.ID {
			myRank = row.Rank
		}
	}
	if op == "getRank" || op == "rankState" || op == "getRankReward" || op == "getCommonRankReward" || op == "upvote" || op == "getUnionRankInfo" {
		field := "rankTid"
		if op == "rankState" || op == "getCommonRankReward" {
			field = "rankType"
		}
		tid, ok := activityNumber(args[field])
		if !ok || d.Rank == 0 || tid != d.Rank && !(id == FeastActivityID && op == "getUnionRankInfo" && tid == 2202) {
			return nil, Deny("rank not configured for activity")
		}
		if raw, exists := args["param"]; exists && raw != nil {
			if n, ok := activityNumber(raw); !ok || n != 0 {
				return nil, Deny("unsupported rank partition")
			}
		}
	}
	switch op {
	case "getRank":
		if id == SongRankActivityID {
			return songRankResult(list, states, myRank, p.Score), nil
		}
		return &RankResult{List: fillActivityDisplayRanks(list), MyRank: myRank, MyValue: p.Score}, nil
	case "rankState":
		return map[string]any{"myRank": myRank, "reward": p.Claim["rank"]}, nil
	case "getRankReward", "getCommonRankReward", "upvote":
		key := "rank"
		prizes := genericRankRewards(myRank)
		amount := int64(1)
		if op == "upvote" {
			key = "vote"
			amount = e.Config.Get("Rank", d.Rank).N("upvote_count")
			prizes = []ActivityPrize{{Item: 101000, Count: amount}}
		}
		if p.Claim[key] || len(list) == 0 || amount <= 0 {
			return nil, Deny("rank reward unavailable")
		}
		if op != "upvote" && (e.activityOpen() || myRank < 1 || myRank > 100) {
			return nil, Deny("rank not settled or not eligible")
		}
		a := NewAward()
		for _, prize := range prizes {
			if err = e.Grant(r, a, prize.Item, prize.Count); err != nil {
				return nil, err
			}
		}
		p.Claim[key] = true
		if err = saveActivityProgress(r, id, p); err != nil {
			return nil, err
		}
		base := int64(2017)
		if op == "upvote" {
			base = 5017
		}
		r.Set(Key(base, id*10000+d.Rank), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": a, "myRank": myRank}, nil
		}
		return a, nil
	case "getUnionRankInfo":
		uid, ok := activityNumber(args["unionId"])
		leader, valid := args["onlyLeader"].(bool)
		if !ok || uid == 0 || !valid {
			return nil, Deny("invalid activity union")
		}
		if id == FeastActivityID && ActivityDisplayUnionCache(uid, Get(r, 1061)) != nil {
			return map[string]any{"list": []any{map[string]any{"roleId": activityDisplayRobot(int(activityRankCatalog.UnionIdBase - uid)), "score": int64(0)}}}, nil
		}
		if uid < 0 {
			return nil, Deny("unknown activity union")
		}
		rows := []any{}
		for _, x := range players {
			if states[x.ID].Union != uid || leader && states[x.ID].UnionJob != 1 {
				continue
			}
			rows = append(rows, map[string]any{"roleId": x.ID, "score": states[x.ID].Score})
		}
		return map[string]any{"list": rows}, nil
	case "joinUnionInfo", "getGroupInfo":
		unionIDs := []int64{}
		unions := []any{}
		members := []any{}
		seen := map[int64]bool{}
		for _, x := range players {
			uid := states[x.ID].Union
			if uid <= 0 {
				continue
			}
			members = append(members, map[string]any{"playerId": x.ID, "pos": states[x.ID].UnionJob})
			if !seen[uid] {
				seen[uid] = true
				unionIDs = append(unionIDs, uid)
				unions = append(unions, map[string]any{"unionId": uid, "unionName": states[x.ID].UnionName, "serverId": Get(x, 1061)})
			}
		}
		if op == "joinUnionInfo" {
			return map[string]any{"unionList": unionIDs}, nil
		}
		return map[string]any{"unionInfoList": unions, "joinMemberList": members, "myUnionId": p.Union, "unionExp": p.UnionExp, "groupId": e.GroupID(), "serverList": e.ServerList()}, nil
	case "getUnionRechargeNameList", "getUnionRechargeRewardNameList":
		if p.Union <= 0 {
			return nil, Deny("no participating union")
		}
		if op == "getUnionRechargeRewardNameList" {
			cid, ok := activityNumber(args["conditionId"])
			if !ok {
				return nil, Deny("invalid condition ID")
			}
			c, err := objective(d, cid)
			if err != nil {
				return nil, err
			}
			if c.Type != 1 {
				return nil, Deny("not a union recharge objective")
			}
			names := []string{}
			for _, x := range players {
				if states[x.ID].Union == p.Union && states[x.ID].Claim[objectiveKey(cid, 0)] {
					name, _ := x.Attributes["7001"].(string)
					names = append(names, name)
				}
			}
			return names, nil
		}
		recharge := []any{}
		for _, x := range players {
			xp := states[x.ID]
			if xp.Union != p.Union || xp.Recharge <= 0 {
				continue
			}
			recharge = append(recharge, map[string]any{"player": map[string]any{"playerId": x.ID, "name": x.Attributes["7001"]}, "recharge": xp.Recharge})
		}
		data := []any{}
		for _, c := range d.Conditions {
			if c.Type == 1 {
				data = append(data, map[string]any{"conditionId": c.ID, "getReward": p.Claim[objectiveKey(c.ID, 0)]})
			}
		}
		return map[string]any{"rechargeUser": recharge, "getRewardData": data}, nil
	}
	return nil, Deny("unknown activity query")
}
