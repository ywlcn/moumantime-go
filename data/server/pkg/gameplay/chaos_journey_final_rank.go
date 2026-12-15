package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const chaosFinalKey = "chaos-journey:final-rank:v1"
const chaosWorshipKey = "chaos-journey:worship:v1"

type ChaosFinalRow struct {
	ID, Player, Server, Flag, Glory, Power int64
	Name                                   string
}
type ChaosFinalBook struct {
	Period          int64
	Guilds, Players []ChaosFinalRow
}

// Both current combat writers only commit whole 1000HP guards. Thus v1
// contribution/1000 is exactly actual kills, not partial damage aggregation.
func (e *Engine) ChaosFinalAccounts(world, actor *storage.Role) ([]string, error) {
	if Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos rank qualification required")
	}
	period, end, _ := e.activityPeriod()
	f, err := readPrivate[*ChaosFinalBook](world, chaosFinalKey)
	if err != nil {
		return nil, err
	}
	if f != nil && f.Period == period && e.Sec() >= end {
		return []string{}, nil
	}
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	if roster == nil || roster.Period != period {
		return []string{}, nil
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, g := range roster.Guilds {
		if g == nil {
			continue
		}
		if len(g.Members) > 512 {
			return nil, Deny("chaos guild exceeds rank bound")
		}
		for id, a := range g.Members {
			if id <= 0 || a == "" || a == world.Account {
				return nil, fmt.Errorf("invalid chaos frozen identity")
			}
			set[a] = true
		}
		if guild := u.Guilds[g.ID]; guild != nil {
			a := guild.Members[guild.Leader].Account
			if a != "" && a != world.Account {
				set[a] = true
			}
		}
	}
	if len(set) > 4096 {
		return nil, Deny("chaos rank participant bound exceeded")
	}
	out := []string{}
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out, nil
}
func (e *Engine) chaosFinal(world, actor *storage.Role, roles map[string]*storage.Role) (*ChaosFinalBook, error) {
	if _, err := e.ChaosFinalAccounts(world, actor); err != nil {
		return nil, err
	}
	period, end, _ := e.activityPeriod()
	f, err := readPrivate[*ChaosFinalBook](world, chaosFinalKey)
	if err != nil {
		return nil, err
	}
	if f != nil && f.Period == period && e.Sec() >= end {
		return f, nil
	}
	f = &ChaosFinalBook{Period: period, Guilds: []ChaosFinalRow{}, Players: []ChaosFinalRow{}}
	roster, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	h, err := readPrivate[*ChaosCityBattleBook](world, chaosCityBattleKey)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	if roster != nil && roster.Period == period && h != nil && h.Period == period {
		scores := map[int64]int64{}
		identities := map[int64]*storage.Role{}
		for uid, contrib := range h.Contributions {
			g := roster.Guilds[uid]
			if g == nil {
				return nil, fmt.Errorf("missing chaos contributor guild")
			}
			sum := int64(0)
			for rid, d := range contrib {
				if d < 0 || d%1000 != 0 || d > 9007199254740991-sum || g.Members[rid] == "" {
					return nil, fmt.Errorf("invalid chaos whole-guard contribution")
				}
				r := roles[g.Members[rid]]
				if r == nil || r.ID != rid || r.Account != g.Members[rid] {
					return nil, Deny("chaos rank participant unavailable")
				}
				if scores[rid] > 9007199254740991-d {
					return nil, fmt.Errorf("chaos player glory overflow")
				}
				scores[rid] += d
				identities[rid] = r
				sum += d
			}
			if sum == 0 {
				continue
			}
			guild := u.Guilds[uid]
			if guild == nil {
				continue
			}
			leader := roles[guild.Members[guild.Leader].Account]
			if leader == nil || leader.ID != guild.Leader || leader.Account != guild.Members[guild.Leader].Account {
				return nil, Deny("chaos actual leader unavailable")
			}
			name, _ := leader.Attributes["7001"].(string)
			power := int64(0)
			for rid, a := range g.Members {
				if guild.Members[rid].Account != a {
					continue
				}
				r := roles[a]
				if r == nil || r.ID != rid || r.Account != a {
					return nil, Deny("chaos rank member unavailable")
				}
				team, er := e.FormationBattleTeam(r, 1)
				if er != nil {
					return nil, er
				}
				for _, giant := range team.Giants {
					if giant.Power < 0 || giant.Power > 9007199254740991-power {
						return nil, fmt.Errorf("chaos rank power overflow")
					}
					power += giant.Power
				}
			}
			f.Guilds = append(f.Guilds, ChaosFinalRow{ID: uid, Player: leader.ID, Server: Get(leader, 1061), Flag: guild.Flag, Glory: sum, Power: power, Name: name})
		}
		for id, d := range scores {
			if d > 0 {
				r := identities[id]
				name, _ := r.Attributes["7001"].(string)
				f.Players = append(f.Players, ChaosFinalRow{ID: id, Player: id, Server: Get(r, 1061), Glory: d, Name: name})
			}
		}
	}
	for _, rows := range [][]ChaosFinalRow{f.Guilds, f.Players} {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Glory == rows[j].Glory {
				return rows[i].ID < rows[j].ID
			}
			return rows[i].Glory > rows[j].Glory
		})
	}
	if e.Sec() >= end {
		if err = writePrivate(world, chaosFinalKey, f); err != nil {
			return nil, err
		}
	}
	return f, nil
}
func (e *Engine) ChaosFinalRank(world, actor *storage.Role, roles map[string]*storage.Role, kind, partition int64) (*ActivityRankListResult, error) {
	if (kind != 2211 && kind != 2212) || partition != 0 {
		return nil, Deny("chaos rank type unavailable")
	}
	f, err := e.chaosFinal(world, actor, roles)
	if err != nil {
		return nil, err
	}
	rows := f.Players
	mine := actor.ID
	if kind == 2211 {
		rows = f.Guilds
		u, er := ReadUnions(world)
		if er != nil {
			return nil, er
		}
		mine = 0
		if g := u.ForRole(actor.ID); g != nil {
			mine = g.ID
		}
	}
	result := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, row := range rows {
		value := row.Glory
		data := map[string]any{"playerId": row.Player}
		if kind == 2211 {
			value /= 1000
			data = map[string]any{"baseData": map[string]any{"unionId": row.ID, "serverId": row.Server, "flag": row.Flag, "trophies": []any{}, "medalType": []any{}}, "masterId": row.Player, "masterName": row.Name, "fightValue": row.Power, "score": value}
		}
		data["rank"] = int64(i + 1)
		data["value"] = strconv.FormatInt(value, 10)
		if row.ID == mine {
			raw, er := json.Marshal(data)
			if er != nil {
				return nil, er
			}
			result.RankMsg.MyRank = int64(i + 1)
			result.RankMsg.MyValue = strconv.FormatInt(value, 10)
			result.RankMsg.MyRankMsg = string(raw)
		}
		if i < 100 {
			list = append(list, data)
		}
	}
	raw, err := json.Marshal(map[string]any{"rankInfo": list})
	if err != nil {
		return nil, err
	}
	result.RankMsg.RankList = string(raw)
	return result, nil
}
func (e *Engine) ChaosWorship(world, actor *storage.Role, roles map[string]*storage.Role) (any, error) {
	period, end, _ := e.activityPeriod()
	if e.Sec() < end {
		return nil, Deny("chaos worship display window required")
	}
	f, err := e.chaosFinal(world, actor, roles)
	if err != nil {
		return nil, err
	}
	if len(f.Guilds) == 0 || f.Guilds[0].Player <= 0 {
		return nil, Deny("chaos actual champion unavailable")
	}
	receipt, err := readPrivate[int64](actor, chaosWorshipKey)
	if err != nil {
		return nil, err
	}
	if receipt == period {
		return nil, Deny("chaos worship already claimed")
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, chaosWorshipKey, period); err != nil {
		return nil, err
	}
	actor.Set(14326, e.Sec())
	return award, nil
}
