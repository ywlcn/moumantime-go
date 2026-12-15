package gameplay

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// This catalog owns local display populations and generic rank rewards. Display
// robots are never written to participants, assets, or settlement ledgers.
//
//go:embed activity_rank_catalog.json
var activityRankCatalogJSON []byte

type activityRankTier struct {
	From, To int64
	Rewards  []ActivityPrize
}
type activityRankCatalogData struct {
	DisplaySize                int
	RobotSeedBase, UnionIdBase int64
	UnionNames                 []string
	LeaderNames                []string
	RewardTiers                []activityRankTier
}

var activityRankCatalog = func() activityRankCatalogData {
	var c activityRankCatalogData
	if err := json.Unmarshal(activityRankCatalogJSON, &c); err != nil {
		panic(err)
	}
	if c.DisplaySize < 3 || c.DisplaySize > 100 || c.RobotSeedBase <= 0 || c.UnionIdBase >= 0 || len(c.UnionNames) < c.DisplaySize || len(c.LeaderNames) < c.DisplaySize {
		panic("invalid activity rank display catalog")
	}
	next := int64(1)
	for _, tier := range c.RewardTiers {
		if tier.From != next || tier.To < tier.From || len(tier.Rewards) == 0 {
			panic("invalid activity rank tiers")
		}
		for _, p := range tier.Rewards {
			if p.Item <= 0 || p.Count <= 0 {
				panic("invalid activity rank reward")
			}
		}
		next = tier.To + 1
	}
	if next != 101 {
		panic("activity rank tiers must cover 1..100")
	}
	return c
}()

func genericRankRewards(rank int64) []ActivityPrize {
	for _, tier := range activityRankCatalog.RewardTiers {
		if rank >= tier.From && rank <= tier.To {
			return tier.Rewards
		}
	}
	return nil
}
func genericRankConfig(id, tid int64) []any {
	if id == 863 && tid == 406 {
		tid = 1
	}
	rows := []any{}
	if tid <= 0 {
		return rows
	}
	for i, tier := range activityRankCatalog.RewardTiers {
		rowID := i + 1
		if id == 865 && tid == 1102 || id == 863 && tid == 2 || id == 867 && tid == 2801 {
			rowID += len(activityRankCatalog.RewardTiers)
		}
		parts := []string{}
		for _, p := range tier.Rewards {
			parts = append(parts, fmt.Sprintf("%d=%d", p.Item, p.Count))
		}
		rows = append(rows, map[string]any{"activityId": id, "id": rowID, "type": tid, "title": "活动排行", "desc": "", "rewards": strings.Join(parts, "|"), "masterRewards": "", "params": fmt.Sprintf("%d|%d|0|0", tier.From, tier.To)})
	}
	if id == 865 && tid == 1101 {
		rows = append(rows, genericRankConfig(id, 1102)...)
	}
	if id == 863 && tid == 1 {
		rows = append(rows, genericRankConfig(id, 2)...)
	}
	if id == 867 && tid == 2802 {
		rows = append(rows, genericRankConfig(id, 2801)...)
	}
	return rows
}

func fillActivityUnionDisplay(rows []socialDisplayRow, server int64) []socialDisplayRow {
	out := append([]socialDisplayRow{}, rows...)
	last := int64(0)
	for _, row := range rows {
		if last == 0 || row.score < last {
			last = row.score
		}
	}
	for i := 0; len(out) < activityRankCatalog.DisplaySize; i++ {
		uid := activityRankCatalog.UnionIdBase - int64(i)
		out = append(out, socialDisplayRow{id: uid, score: displayRobotScore(i, last, len(rows) > 0), data: map[string]any{"baseData": map[string]any{"unionId": uid, "name": activityRankCatalog.UnionNames[i], "serverId": server, "flag": 1, "trophies": []any{}, "medalType": []any{}}, "masterId": activityDisplayRobot(i), "masterName": activityRankCatalog.LeaderNames[i], "fightValue": int64(100000)}})
	}
	return out
}
func activityDisplayRobot(index int) int64 {
	return -(activityRankCatalog.RobotSeedBase+int64(index))*1000 - 998
}
func displayRobotScore(index int, last int64, occupied bool) int64 {
	score := int64(activityRankCatalog.DisplaySize-index) * 100
	if occupied && score >= last {
		score = max(int64(0), min(last-1, int64(activityRankCatalog.DisplaySize-index)*last/int64(activityRankCatalog.DisplaySize+1)))
	}
	return score
}
func fillActivityDisplayRanks(rows []RankRow) []RankRow {
	out := append([]RankRow{}, rows...)
	if len(out) > 100 {
		return out[:100]
	}
	last := int64(0)
	if len(rows) > 0 {
		last = rows[len(rows)-1].Score
	}
	for i := 0; len(out) < activityRankCatalog.DisplaySize; i++ {
		out = append(out, RankRow{ID: activityDisplayRobot(i), Rank: int64(len(out) + 1), Score: displayRobotScore(i, last, len(rows) > 0), Param: "0000"})
	}
	return out
}
func ActivityDisplayUnionCache(id, server int64) map[string]any {
	index := activityRankCatalog.UnionIdBase - id
	if index < 0 || index >= int64(len(activityRankCatalog.UnionNames)) {
		return nil
	}
	return map[string]any{"uid": id, "name": activityRankCatalog.UnionNames[index], "level": 6, "leader": activityDisplayRobot(int(index)), "flag": 1, "decoration": 0, "leadership": int64(100000), "cacheTime": 0, "vsn": 1, "trophiesCount": []any{}, "medalType": []any{}, "serverId": server}
}
