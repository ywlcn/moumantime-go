package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// Pair accounting starts with this implementation; earlier losses are never
// assigned to an invented opponent. The enclosing attack transaction owns it.
type TerritoryPairLedger struct {
	Period, Round, Server, Since int64
	Damage                       map[int64]map[int64]int64
}

func (e *Engine) territoryPairDamage(shared *storage.Role, s *UnionAreaWarSceneState, damage int64) error {
	key := fmt.Sprintf("union-area-war:pairs-v1:%d:%d", s.ServerID, s.Round)
	l, err := readPrivate[*TerritoryPairLedger](shared, key)
	if err != nil {
		return err
	}
	if l == nil || l.Period != s.Period {
		l = &TerritoryPairLedger{Period: s.Period, Round: s.Round, Server: s.ServerID, Since: e.Sec(), Damage: map[int64]map[int64]int64{}}
	}
	if l.Server != s.ServerID || l.Round != s.Round || l.Damage == nil || damage < 0 {
		return Deny("territory pair ledger invalid")
	}
	if l.Damage[s.UnionID] == nil {
		l.Damage[s.UnionID] = map[int64]int64{}
	}
	if l.Damage[s.UnionID][s.Target] > 9007199254740991-damage {
		return Deny("territory pair damage overflow")
	}
	l.Damage[s.UnionID][s.Target] += damage
	return writePrivate(shared, key, l)
}

type territoryTopRow struct {
	RoleID     int64 `json:"roleId"`
	UnionID    int64 `json:"unionId"`
	FightValue int64 `json:"fightValue"`
}
type territoryTopSnapshot struct {
	Period, Round int64
	Rows          []territoryTopRow
}

// Query-only commands share exactly the same frozen membership boundary as
// attacks. Thin legacy wrappers have no response consumer; their local views
// expose real counts/rosters rather than returning generic success.
func (e *Engine) UnionAreaWarReports(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 820 || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory reports locked")
	}
	if op == "stronghold_list_update" {
		return e.UnionAreaWarField(shared, actor, players, "stronghold_list", args)
	}
	w, err := e.unionAreaWarWorld(shared, players, Get(actor, 1061))
	if err != nil {
		return nil, err
	}
	if w.Frozen == 0 {
		return nil, Deny("territory report grouping not frozen")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if own == nil || own.Members[actor.ID].Account != actor.Account || own.Members[actor.ID].Joined > w.Period+86400 {
		return nil, Deny("territory report membership required")
	}
	idx := -1
	for i, v := range w.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		if v.Union == own.ID && v.Members[actor.ID] == actor.Account {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, Deny("territory report qualification required")
	}
	rows := []UnionAreaWarEntry{}
	for i, v := range w.Entries {
		if int64(i) < unionAreaWarCutoff && i/7 == idx/7 {
			rows = append(rows, v)
		}
	}
	target := args.N("unionId")
	if target == 0 {
		target = own.ID
	}
	var entry *UnionAreaWarEntry
	for i := range rows {
		if rows[i].Union == target {
			entry = &rows[i]
		}
	}
	if entry == nil {
		return nil, Deny("territory report outside own group")
	}
	round, phase := e.unionAreaWarStage()
	if round == 0 {
		round = 3
	}
	switch op {
	case "group_count":
		return map[string]any{"groupId": idx/7 + 1, "count": len(rows), "memberCount": len(entry.Members)}, nil
	case "member_list":
		return e.UnionAreaWarDamage(shared, actor, players, "union_damage_info", gameconfig.Row{"activityId": 820, "unionId": target})
	case "unionTopInfo":
		if phase != 3 {
			return nil, Deny("territory representatives available during siege")
		}
		key := fmt.Sprintf("union-area-war:top-v1:%d:%d", w.ServerID, idx/7+1)
		snap, er := readPrivate[*territoryTopSnapshot](shared, key)
		if er != nil {
			return nil, er
		}
		if snap == nil || snap.Period != w.Period || snap.Round != round {
			snap = &territoryTopSnapshot{Period: w.Period, Round: round, Rows: []territoryTopRow{}}
			for _, v := range rows {
				best := territoryTopRow{UnionID: v.Union}
				for id, acc := range v.Members {
					r := players[acc]
					if r == nil || r.ID != id {
						return nil, ErrUnionParticipants
					}
					power := int64(0)
					for _, kind := range e.Config.Tables["SoldierType"] {
						n := max(int64(0), Get(r, Key(55099, kind.N("tid"))))
						if power > 9007199254740991-n {
							return nil, Deny("territory representative power overflow")
						}
						power += n
					}
					if best.RoleID == 0 || power > best.FightValue || power == best.FightValue && id < best.RoleID {
						best.RoleID = id
						best.FightValue = power
					}
				}
				if best.RoleID != 0 {
					snap.Rows = append(snap.Rows, best)
				}
			}
			sort.Slice(snap.Rows, func(i, j int) bool {
				if snap.Rows[i].FightValue != snap.Rows[j].FightValue {
					return snap.Rows[i].FightValue > snap.Rows[j].FightValue
				}
				return snap.Rows[i].UnionID < snap.Rows[j].UnionID
			})
			if len(snap.Rows) == 0 {
				return nil, Deny("territory representatives unavailable")
			}
			if er = writePrivate(shared, key, snap); er != nil {
				return nil, er
			}
		}
		return map[string]any{"topOneInfos": snap.Rows}, nil
	case "report", "report_detail":
		if args.N("type") != 1 && args.N("type") != 2 {
			return nil, Deny("invalid territory report direction")
		}
		l, er := readPrivate[*TerritoryPairLedger](shared, fmt.Sprintf("union-area-war:pairs-v1:%d:%d", w.ServerID, round))
		if er != nil {
			return nil, er
		}
		since := int64(0)
		if l != nil && l.Period == w.Period {
			if l.Server != w.ServerID || l.Round != round || l.Damage == nil {
				return nil, Deny("invalid territory pair ledger")
			}
			since = l.Since * 1000
		} else {
			l = nil
		}
		if _, er = e.unionAreaWarAdvanceRound(shared, w, players); er != nil {
			return nil, er
		}
		info := []map[string]any{}
		targetGuild := u.Guilds[target]
		if targetGuild == nil {
			return nil, Deny("territory report guild unavailable")
		}
		targetCity, er := e.unionAreaWarEnsureCity(shared, w, players, targetGuild, entry)
		if er != nil {
			return nil, er
		}
		for _, v := range rows {
			if v.Union == target {
				continue
			}
			g := u.Guilds[v.Union]
			if g == nil {
				return nil, Deny("territory report guild unavailable")
			}
			city, er := e.unionAreaWarEnsureCity(shared, w, players, g, &v)
			if er != nil {
				return nil, er
			}
			damage, hurt := int64(0), int64(0)
			if l != nil {
				damage = l.Damage[target][v.Union]
				hurt = l.Damage[v.Union][target]
			}
			name := ""
			if acc := v.Members[g.Leader]; acc != "" {
				r := players[acc]
				if r == nil || r.ID != g.Leader {
					return nil, ErrUnionParticipants
				}
				name, _ = r.Attributes["7001"].(string)
			}
			hp := city.HP
			if args.N("type") == 1 {
				hp = targetCity.HP
			}
			info = append(info, map[string]any{"baseData": map[string]any{"unionId": v.Union, "serverId": v.ServerID, "name": v.Name, "flag": v.Flag}, "leaderName": name, "damageValue": damage, "hurtValue": hurt, "maxHp": hp})
		}
		sort.SliceStable(info, func(i, j int) bool {
			k := "damageValue"
			if args.N("type") == 2 {
				k = "hurtValue"
			}
			return info[i][k].(int64) > info[j][k].(int64)
		})
		return map[string]any{"infoList": info, "damageStatsVersion": 1, "damageStatsSince": since, "round": round}, nil
	default:
		return nil, Deny("unknown territory report operation")
	}
}
