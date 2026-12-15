package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type territoryVote struct {
	Role, Server int64
	Name         string
	Unions       []int64
	Received     bool
}
type territoryFinal struct {
	Period, Group int64
	Votes         map[int64]*territoryVote
	Worship       map[int64]bool
	Final         bool
	Order         []int64
	Player        map[string]any
}

func territoryGuessConditions() []any {
	rows := []any{}
	for n := 1; n <= 3; n++ {
		rows = append(rows, map[string]any{"id": n, "type": 111, "value": n, "desc": fmt.Sprintf("命中%d个三甲联盟", n), "rewards": fmt.Sprintf("101000=%d", n*5)})
	}
	return rows
}
func (e *Engine) territoryFinalState(shared, actor *storage.Role, players map[string]*storage.Role) (*territoryFinal, *UnionAreaWarWorld, []UnionAreaWarEntry, map[int64]int64, string, error) {
	if _, err := e.UnionAreaWarReports(shared, actor, players, "group_count", gameconfig.Row{"activityId": 820}); err != nil {
		return nil, nil, nil, nil, "", err
	}
	w, err := e.unionAreaWarWorld(shared, players, Get(actor, 1061))
	if err != nil {
		return nil, nil, nil, nil, "", err
	}
	idx := -1
	for i, v := range w.Entries {
		if v.Members[actor.ID] == actor.Account {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, nil, nil, nil, "", Deny("territory final membership required")
	}
	key := fmt.Sprintf("union-area-war:final-v1:%d:%d", w.ServerID, idx/7+1)
	f, err := readPrivate[*territoryFinal](shared, key)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}
	if f == nil || f.Period != w.Period {
		f = &territoryFinal{Period: w.Period, Group: int64(idx/7 + 1), Votes: map[int64]*territoryVote{}, Worship: map[int64]bool{}, Order: []int64{}}
	}
	if f.Votes == nil || f.Worship == nil {
		return nil, nil, nil, nil, "", Deny("territory final state invalid")
	}
	rows := []UnionAreaWarEntry{}
	for i, v := range w.Entries {
		if i/7 == idx/7 && int64(i) < unionAreaWarCutoff {
			rows = append(rows, v)
		}
	}
	scores := map[int64]int64{}
	roleScores := map[int64]int64{}
	roleUnion := map[int64]int64{}
	for round := int64(1); round <= 3; round++ {
		l, er := readPrivate[*TerritoryDamageLedger](shared, fmt.Sprintf("union-area-war:damage-v1:%d:%d", w.ServerID, round))
		if er != nil {
			return nil, nil, nil, nil, "", er
		}
		if l == nil || l.Period != w.Period {
			continue
		}
		for id, m := range l.Members {
			if m.Damage < 0 || scores[m.Union] > 9007199254740991-m.Damage {
				return nil, nil, nil, nil, "", Deny("territory final score overflow")
			}
			scores[m.Union] += m.Damage
			roleScores[id] += m.Damage
			roleUnion[id] = m.Union
		}
	}
	_, end, _ := e.activityPeriod()
	if !f.Final && e.Sec() >= end {
		sorted := append([]UnionAreaWarEntry{}, rows...)
		sort.Slice(sorted, func(i, j int) bool {
			if scores[sorted[i].Union] != scores[sorted[j].Union] {
				return scores[sorted[i].Union] > scores[sorted[j].Union]
			}
			return sorted[i].Union < sorted[j].Union
		})
		for _, v := range sorted {
			f.Order = append(f.Order, v.Union)
		}
		f.Final = true
		if len(sorted) >= 3 && scores[sorted[0].Union] > 0 {
			best := int64(0)
			for id, score := range roleScores {
				if roleUnion[id] == sorted[0].Union && (best == 0 || score > roleScores[best] || score == roleScores[best] && id < best) {
					best = id
				}
			}
			for _, r := range players {
				if r.ID == best {
					name, _ := r.Attributes["7001"].(string)
					f.Player = map[string]any{"playerId": r.ID, "roleId": r.ID, "serverId": Get(r, 1061), "nickName": name, "name": name, "figure": Get(r, 3003), "icon": Get(r, 4003), "border": Get(r, 5003), "title": Get(r, 6003), "level": Get(r, 5001)}
					break
				}
			}
		}
	}
	if err = writePrivate(shared, key, f); err != nil {
		return nil, nil, nil, nil, "", err
	}
	return f, w, rows, scores, key, nil
}
func territoryGuessHits(v *territoryVote, f *territoryFinal) int64 {
	if v == nil || !f.Final {
		return 0
	}
	hits := int64(0)
	for _, id := range v.Unions {
		for _, top := range f.Order[:min(3, len(f.Order))] {
			if id == top {
				hits++
			}
		}
	}
	return hits
}

func (e *Engine) territoryFinalBase(shared, actor *storage.Role, players map[string]*storage.Role, out map[string]any) error {
	_, phase := e.unionAreaWarStage()
	if phase != 4 || gameconfig.Number(out["group"]) == 0 {
		return nil
	}
	f, _, rows, _, _, err := e.territoryFinalState(shared, actor, players)
	if err != nil {
		return err
	}
	if f.Player == nil || len(f.Order) < 3 {
		return nil
	}
	top := []any{}
	for _, id := range f.Order[:3] {
		for _, v := range rows {
			if v.Union == id {
				top = append(top, map[string]any{"unionId": v.Union, "name": v.Name, "flag": v.Flag, "serverId": v.ServerID})
			}
		}
	}
	out["topPlayer"] = f.Player
	out["topUnion"] = top
	out["canWorship"] = !f.Worship[actor.ID] && gameconfig.Number(f.Player["playerId"]) != actor.ID
	return nil
}

func (e *Engine) UnionAreaWarFinal(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 820 {
		return nil, Deny("invalid territory activity")
	}
	f, _, rows, scores, key, err := e.territoryFinalState(shared, actor, players)
	if err != nil {
		return nil, err
	}
	round, phase := e.unionAreaWarStage()
	v := f.Votes[actor.ID]
	switch op {
	case "guess_info":
		if round < 3 && phase != 4 {
			return nil, Deny("territory guess not open")
		}
		selected := []int64{}
		received := false
		if v != nil {
			selected = v.Unions
			received = v.Received
		}
		info := []any{}
		achieved := []int64{0, 0, 0}
		for _, vote := range f.Votes {
			hits := territoryGuessHits(vote, f)
			if hits > 0 {
				achieved[hits-1]++
			}
		}
		for _, entry := range rows {
			count := 0
			for _, vote := range f.Votes {
				for _, id := range vote.Unions {
					if id == entry.Union {
						count++
					}
				}
			}
			info = append(info, map[string]any{"rankInfo": map[string]any{"baseData": map[string]any{"unionId": entry.Union, "name": entry.Name, "flag": entry.Flag, "serverId": entry.ServerID}, "score": scores[entry.Union]}, "selectedCount": count, "out": false})
		}
		return map[string]any{"infoList": info, "unionIdArr": selected, "receive": received, "rewardRankAchi": achieved}, nil
	case "guess_names":
		n := args.N("param")
		if !f.Final || n < 1 || n > 3 {
			return nil, Deny("territory guess results unavailable")
		}
		list := []any{}
		ids := []int64{}
		for id := range f.Votes {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			vote := f.Votes[id]
			if territoryGuessHits(vote, f) == n {
				list = append(list, map[string]any{"name": vote.Name, "serverId": vote.Server})
			}
		}
		return map[string]any{"playerList": list}, nil
	case "guess":
		if round != 3 || phase == 3 || f.Final {
			return nil, Deny("territory guesses closed")
		}
		ids, ok := args["unionIdArr"].([]int64)
		if !ok || len(ids) != 3 {
			return nil, Deny("select three different actual unions")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			found := false
			for _, entry := range rows {
				if entry.Union == id {
					found = true
				}
			}
			if !found || seen[id] {
				return nil, Deny("invalid territory prediction")
			}
			seen[id] = true
		}
		name, _ := actor.Attributes["7001"].(string)
		f.Votes[actor.ID] = &territoryVote{Role: actor.ID, Server: Get(actor, 1061), Name: name, Unions: append([]int64{}, ids...)}
		if err = writePrivate(shared, key, f); err != nil {
			return nil, err
		}
		return map[string]any{"awardData": NewAward()}, nil
	case "guess_reward":
		if !f.Final || v == nil || v.Received {
			return nil, Deny("territory prediction reward unavailable")
		}
		hits := territoryGuessHits(v, f)
		if hits == 0 {
			return nil, Deny("territory prediction did not match")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, hits*5); err != nil {
			return nil, err
		}
		v.Received = true
		if err = writePrivate(shared, key, f); err != nil {
			return nil, err
		}
		return map[string]any{"awardData": award}, nil
	case "worship":
		if !f.Final || f.Player == nil || f.Worship[actor.ID] || gameconfig.Number(f.Player["playerId"]) == actor.ID {
			return nil, Deny("territory worship unavailable")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, 5); err != nil {
			return nil, err
		}
		f.Worship[actor.ID] = true
		if err = writePrivate(shared, key, f); err != nil {
			return nil, err
		}
		return map[string]any{"playerData": f.Player, "awardData": award}, nil
	default:
		return nil, Deny("unknown territory final operation")
	}
}
