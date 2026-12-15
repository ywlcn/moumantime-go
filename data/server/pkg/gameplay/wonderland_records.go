package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Logs project actual discovered cells. No synthetic battle, reward or payment
// is inserted. Clearing automatic summaries never clears authoritative awards.
func (e *Engine) WonderlandRecords(world, actor *storage.Role, roles map[string]*storage.Role, op string, activity, target int64) (any, error) {
	if activity != 819 {
		return nil, Deny("invalid wonderland records activity")
	}
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	g := book.Groups[u.Group]
	switch op {
	case "getBossMember":
		if boss := g.BossDays[e.wonderBossDay()]; boss != nil {
			return map[string]any{"bossMember": boss.members(g), "energyCostToday": boss.Attacks}, nil
		}
		out, er := e.WonderlandRoster(world, actor, roles, 819, 0, nil)
		if er != nil {
			return nil, er
		}
		rows := out.(map[string]any)["userData"].([]map[string]any)
		scores := wonderExplorationScores(g)
		for _, row := range rows {
			row["score"] = scores[row["userId"].(int64)]
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i]["score"].(int64) > rows[j]["score"].(int64) })
		// Holy-pillar boss attacks are not enabled by this query; zero is actual
		// consumed holy-pillar energy, not a grant of combat qualification.
		return map[string]any{"bossMember": rows, "energyCostToday": int64(0)}, nil
	case "bossRank":
		if boss := g.BossDays[e.wonderBossDay()]; boss != nil && boss.Monster == target {
			return e.WonderlandBossRank(world, actor, boss.Day)
		}
		if target <= 0 {
			return nil, Deny("wonderland boss id required")
		}
		b, er := readPrivate[*WonderlandBattle](actor, wonderBattleKey)
		if er != nil {
			return nil, er
		}
		if b == nil || !b.Entered || b.Period != u.Period || b.Group != u.Group || b.Island != u.Island {
			return nil, Deny("wonderland battlefield not entered")
		}
		guardian := wonderGuardians(g, wonderFloorID(u))[u.Island]
		if guardian == nil || guardian.Monster != target {
			return nil, Deny("wonderland actual guardian unavailable")
		}
		list := []map[string]any{}
		for id, c := range guardian.Contributions {
			if g.Members[id] == "" {
				continue
			}
			list = append(list, map[string]any{"userId": id, "reBlood": c.Damage, "time": c.Time * 1000})
		}
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a["reBlood"] != b["reBlood"] {
				return a["reBlood"].(int64) > b["reBlood"].(int64)
			}
			return a["userId"].(int64) < b["userId"].(int64)
		})
		return map[string]any{"rankList": list, "monsterData": guardian.monster()}, nil
	case "userLog", "unionLog":
		ownOnly := op == "userLog"
		floors := []int64{1}
		for id := range g.Floors {
			if id != 1 {
				floors = append(floors, id)
			}
		}
		sort.Slice(floors, func(i, j int) bool { return floors[i] > floors[j] })
		rows := []any{}
		allowed := map[int64]bool{}
		for _, id := range accounts {
			allowed[id] = true
		}
		for _, id := range floors {
			floor := wonderFloorState(g, id)
			if floor == nil {
				continue
			}
			for _, island := range floor.Islands {
				for j := len(island.Lattice) - 1; j >= 0; j-- {
					cell := island.Lattice[j]
					event, ok := cell.Event.(map[string]any)
					if !ok {
						continue
					}
					finder := gameconfig.Number(event["findUser"])
					if !allowed[finder] || ownOnly && finder != actor.ID {
						continue
					}
					rows = append(rows, map[string]any{"floorId": id, "islandId": island.ID, "userId": finder, "position": cell.Position, "eventData": event, "finishFlag": cell.Finish})
					if len(rows) >= 100 {
						return map[string]any{"logList": rows}, nil
					}
				}
			}
		}
		return map[string]any{"logList": rows}, nil
	case "autoRewardLst", "clearAutoReward":
		// The original wrappers have no caller in this build. The local summary
		// queue is populated only by completed automatic operations, never on read.
		st, er := readPrivate[*WonderlandAutoSummary](actor, "wonderland:auto-summary:v1")
		if er != nil {
			return nil, er
		}
		if st == nil || st.Period != u.Period {
			st = &WonderlandAutoSummary{Period: u.Period, Rows: []any{}}
		}
		if op == "clearAutoReward" {
			st.Rows = []any{}
			if er = writePrivate(actor, "wonderland:auto-summary:v1", st); er != nil {
				return nil, er
			}
			return map[string]any{}, nil
		}
		return map[string]any{"rewardList": st.Rows}, nil
	default:
		return nil, Deny("unknown wonderland records operation")
	}
}

type WonderlandAutoSummary struct {
	Period int64
	Rows   []any
}
