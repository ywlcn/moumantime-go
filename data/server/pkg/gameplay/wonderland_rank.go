package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type WonderlandRankRow struct {
	ID, Value int64
	Data      map[string]any
}
type WonderlandRanks struct {
	Members         map[int64][]WonderlandChampionMember
	Eligible        map[int64]int64
	Period          int64
	Personal, Union []WonderlandRankRow
}

func (e *Engine) WonderlandRankAccounts(world, actor *storage.Role) ([]string, error) {
	p, _, show := e.activityPeriod()
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	if Get(actor, Key(2004, 6160)) == 0 || Get(actor, 1061) <= 0 || e.Sec() < p+86400 || e.Sec() >= show || u == nil || u.Period != p {
		return nil, Deny("wonderland rank unavailable")
	}
	b, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Period != p || b.Groups[u.Group] == nil || b.Groups[u.Group].Members[actor.ID] != actor.Account {
		return nil, Deny("wonderland rank participant unavailable")
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, g := range b.Groups {
		if g == nil {
			continue
		}
		for _, account := range g.Members {
			if account == "" || account == world.Account {
				return nil, Deny("invalid wonderland participant")
			}
			set[account] = true
		}
		if guild := unions.Guilds[g.Union]; guild != nil {
			if m, ok := guild.Members[guild.Leader]; ok && m.Account != "" {
				set[m.Account] = true
			}
		}
	}
	if len(set) > 8192 {
		return nil, Deny("wonderland rank member limit")
	}
	out := []string{}
	for account := range set {
		out = append(out, account)
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) wonderRanks(world, actor *storage.Role, roles map[string]*storage.Role) (*WonderlandRanks, error) {
	accounts, err := e.WonderlandRankAccounts(world, actor)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		r := roles[account]
		if r == nil {
			return nil, ErrUnionParticipants
		}
		if r.ID <= 0 || r.Account != account {
			return nil, Deny("wonderland actual rank member unavailable")
		}
	}
	p, end, _ := e.activityPeriod()
	key := fmt.Sprintf("wonderland:rank:%d", Get(actor, 1061))
	f, err := readPrivate[*WonderlandRanks](world, key)
	if err != nil {
		return nil, err
	}
	if f != nil && f.Period == p {
		return f, nil
	}
	f = &WonderlandRanks{Members: map[int64][]WonderlandChampionMember{}, Eligible: map[int64]int64{}, Period: p, Personal: []WonderlandRankRow{}, Union: []WonderlandRankRow{}}
	b, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	for _, g := range b.Groups {
		if g == nil {
			continue
		}
		scores := wonderExplorationScores(g)
		sum, power := int64(0), int64(0)
		for id, account := range g.Members {
			r := roles[account]
			if r.ID != id {
				return nil, Deny("wonderland rank identity mismatch")
			}
			if Get(r, 1061) != Get(actor, 1061) {
				continue
			}
			if guild := unions.Guilds[g.Union]; guild != nil {
				if m, ok := guild.Members[id]; ok && m.Account == account {
					f.Eligible[id] = g.Union
				}
			}
			value := scores[id]
			memberPower := int64(0)
			sum += value
			if value > 0 {
				f.Personal = append(f.Personal, WonderlandRankRow{ID: id, Value: value, Data: map[string]any{"playerId": id, "value": strconv.FormatInt(value, 10)}})
			}
			memberPower, er := e.wonderParticipantPower(world, r)
			if er != nil {
				return nil, er
			}
			if power > 9007199254740991-memberPower {
				return nil, Deny("wonderland rank power overflow")
			}
			power += memberPower
			if guild := unions.Guilds[g.Union]; guild != nil {
				if member, ok := guild.Members[id]; ok && member.Account == account {
					f.Members[g.Union] = append(f.Members[g.Union], WonderlandChampionMember{UserID: id, Power: memberPower, Pos: member.Job, Score: value, UnionData: WonderlandChampionBoat{BoatLevel: g.Level, BoatExp: g.Exp, MaxFloorID: wonderMaxFloor(g)}})
				}
			}
		}
		if g.Union <= 0 || sum <= 0 {
			continue
		}
		guild := unions.Guilds[g.Union]
		if guild == nil {
			continue
		}
		member, ok := guild.Members[guild.Leader]
		if !ok {
			continue
		}
		leader := roles[member.Account]
		if leader == nil || leader.ID != guild.Leader {
			return nil, ErrUnionParticipants
		}
		if Get(leader, 1061) != Get(actor, 1061) {
			continue
		}
		name, _ := leader.Attributes["7001"].(string)
		f.Union = append(f.Union, WonderlandRankRow{ID: g.Union, Value: sum, Data: map[string]any{"baseData": map[string]any{"unionId": g.Union, "serverId": Get(leader, 1061), "flag": guild.Flag, "trophies": []any{}, "medalType": []any{}}, "masterId": leader.ID, "masterName": name, "fightValue": power, "score": sum, "value": strconv.FormatInt(sum, 10)}})
	}
	for _, rows := range [][]WonderlandRankRow{f.Personal, f.Union} {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Value == rows[j].Value {
				return rows[i].ID < rows[j].ID
			}
			return rows[i].Value > rows[j].Value
		})
		for i := range rows {
			rows[i].Data["rank"] = int64(i + 1)
		}
	}
	if e.Sec() >= end {
		if err = writePrivate(world, key, f); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (e *Engine) WonderlandRank(world, actor *storage.Role, roles map[string]*storage.Role, kind, partition int64) (*ActivityRankListResult, error) {
	if kind == 1613 {
		return e.WonderlandBossRank(world, actor, partition)
	}
	if (partition != 0 && !(kind == 1611 && partition == 1)) || (kind != 1610 && kind != 1611) {
		return nil, Deny("unsupported wonderland rank")
	}
	f, err := e.wonderRanks(world, actor, roles)
	if err != nil {
		return nil, err
	}
	rows, mine := f.Personal, actor.ID
	if kind == 1611 {
		rows = f.Union
		mine = 0
		unions, er := e.wonderlandUnions(world)
		if er != nil {
			return nil, er
		}
		if g := unions.ForRole(actor.ID); g != nil {
			mine = g.ID
		}
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, r := range rows {
		if r.ID == mine {
			raw, er := json.Marshal(r.Data)
			if er != nil {
				return nil, er
			}
			out.RankMsg.MyRank = int64(i + 1)
			out.RankMsg.MyValue = strconv.FormatInt(r.Value, 10)
			out.RankMsg.MyRankMsg = string(raw)
		}
		if i < 100 {
			list = append(list, r.Data)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	out.RankMsg.RankList = string(raw)
	return out, nil
}
