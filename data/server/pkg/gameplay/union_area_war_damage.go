package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Historical damage attribution survives membership changes. Load frozen
// accounts as well as current guild accounts; never substitute a made-up name.
func UnionAreaWarDamageAccounts(shared *storage.Role, server int64) ([]string, error) {
	accounts, err := UnionAreaWarAccounts(shared)
	if err != nil {
		return nil, err
	}
	w, err := readPrivate[*UnionAreaWarWorld](shared, fmt.Sprintf("union-area-war:world:%d", server))
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, a := range accounts {
		set[a] = true
	}
	if w != nil {
		for _, r := range w.Entries {
			for _, a := range r.Members {
				if a != "" {
					set[a] = true
				}
			}
		}
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) UnionAreaWarDamage(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 820 || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory damage view locked")
	}
	if op != "union_damage_info" && op != "union_group_damage_info" {
		return nil, Deny("territory damage view unavailable")
	}
	server := Get(actor, 1061)
	w, err := e.unionAreaWarWorld(shared, players, server)
	if err != nil {
		return nil, err
	}
	if w.Frozen == 0 {
		return nil, Deny("territory damage group not frozen")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if own == nil || own.Members[actor.ID].Account != actor.Account || own.Members[actor.ID].Joined > w.Period+86400 {
		return nil, Deny("territory damage membership required")
	}
	ownIndex, targetIndex := -1, -1
	target := args.N("unionId")
	for i, r := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		if r.Union == own.ID && r.Members[actor.ID] == actor.Account {
			ownIndex = i
		}
		if r.Union == target {
			targetIndex = i
		}
	}
	if ownIndex < 0 || targetIndex < 0 || ownIndex/7 != targetIndex/7 {
		return nil, Deny("territory damage outside own frozen group")
	}
	group := int64(targetIndex/7 + 1)
	entry := w.Entries[targetIndex]
	current, _ := e.unionAreaWarStage()
	if current == 0 {
		current = 3
	}
	ledgers := map[int64]*TerritoryDamageLedger{}
	for round := int64(1); round <= current; round++ {
		l, er := readPrivate[*TerritoryDamageLedger](shared, fmt.Sprintf("union-area-war:damage-v1:%d:%d", server, round))
		if er != nil {
			return nil, er
		}
		if l == nil || l.Period != w.Period {
			continue
		}
		if l.Version != 1 || l.Server != server || l.Round != round {
			return nil, Deny("territory damage version invalid")
		}
		ledgers[round] = l
	}
	if op == "union_damage_info" {
		l := ledgers[current]
		since := int64(0)
		if l != nil {
			since = l.Started * 1000
		}
		type memberRow struct {
			PlayerID   int64  `json:"playerId" msgpack:"playerId"`
			MemberName string `json:"memberName" msgpack:"memberName"`
			Score      int64  `json:"score" msgpack:"score"`
		}
		rows := []memberRow{}
		for id, account := range entry.Members {
			r := players[account]
			if r == nil || r.ID != id || r.Account != account {
				return nil, ErrUnionParticipants
			}
			score := int64(0)
			if l != nil && l.Members[id] != nil && l.Members[id].Union == target {
				score = l.Members[id].Damage
			}
			name, _ := r.Attributes["7001"].(string)
			rows = append(rows, memberRow{PlayerID: id, MemberName: name, Score: score})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Score != rows[j].Score {
				return rows[i].Score > rows[j].Score
			}
			return rows[i].PlayerID < rows[j].PlayerID
		})
		return map[string]any{"playerInfo": rows, "round": current, "damageStatsVersion": int64(1), "damageStatsSince": since}, nil
	}
	info := []any{}
	for round := int64(1); round <= current; round++ {
		l := ledgers[round]
		if l == nil {
			continue
		}
		scores := map[int64]int64{}
		for _, m := range l.Members {
			scores[m.Union] += m.Damage
		}
		ids := []int64{}
		for i, r := range w.Entries {
			if int64(i) >= unionAreaWarCutoff {
				break
			}
			if int64(i/7+1) == group {
				ids = append(ids, r.Union)
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			if scores[ids[i]] != scores[ids[j]] {
				return scores[ids[i]] > scores[ids[j]]
			}
			return ids[i] < ids[j]
		})
		rank := int64(0)
		for i, id := range ids {
			if id == target {
				rank = int64(i + 1)
			}
		}
		// No combat-point currency/settlement exists. Zero is the actual awarded
		// combat points, not a conversion of construction Results.Score.
		info = append(info, map[string]any{"round": round, "groupId": group, "danId": int64(1), "score": scores[target], "point": int64(0), "rank": rank, "damageStatsVersion": l.Version, "damageStatsSince": l.Started * 1000})
	}
	return map[string]any{"info": info, "damageStatsVersion": int64(1)}, nil
}
