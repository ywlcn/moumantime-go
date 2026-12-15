package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type SixCampScoreLedger struct{ Period, Score int64 }

// First rollout adopts existing real cumulative military merit. Subsequent periods
// start at zero; all new military score producers update this role-owned ledger.
func (e *Engine) sixCampScoreLedger(actor *storage.Role) (*SixCampScoreLedger, error) {
	start, _, _ := e.activityPeriod()
	v, err := readPrivate[*SixCampScoreLedger](actor, "six-camp:score")
	if err != nil {
		return nil, err
	}
	if v == nil {
		peak, er := readPrivate[int64](actor, "six-camp-peak:merit-lifetime")
		if er != nil {
			return nil, er
		}
		total := Get(actor, Key(2005, 139002))
		if peak < 0 || peak > total {
			return nil, Deny("invalid peak merit adoption")
		}
		v = &SixCampScoreLedger{Period: start, Score: total - peak}
	} else if v.Period != start {
		v = &SixCampScoreLedger{Period: start}
	}
	return v, nil
}
func (e *Engine) SixCampRoster(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 812 || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("six camp locked")
	}
	v, u, err := e.sixCampPrepare(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	if own == nil || v.Unions[own.ID] == nil || v.EnteredUnion[actor.ID] != own.ID {
		return nil, Deny("six camp entry required")
	}
	if op == "getFloorUnionNum" {
		count := int64(0)
		for id := range v.Unions {
			if g := u.Guilds[id]; g != nil && len(g.Members) > 0 {
				count++
			}
		}
		return map[string]any{"floorNumInfoList": []any{map[string]any{"floor": int64(10000), "unionNum": count}, map[string]any{"floor": int64(10001), "unionNum": int64(0)}, map[string]any{"floor": int64(10002), "unionNum": int64(0)}}}, nil
	}
	if op == "unionScoreList" {
		rows := []map[string]any{}
		for id, reg := range v.Unions {
			guild := u.Guilds[id]
			if guild == nil || len(guild.Members) == 0 || reg.Group != v.Unions[own.ID].Group {
				continue
			}
			score, er := e.SixCampGroupMemberScore(shared, players, id)
			if er != nil {
				return nil, er
			}
			rows = append(rows, map[string]any{"unionId": id, "unionName": guild.Name, "score": score})
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a["score"].(int64) != b["score"].(int64) {
				return a["score"].(int64) > b["score"].(int64)
			}
			return a["unionId"].(int64) < b["unionId"].(int64)
		})
		for i, row := range rows {
			row["rank"] = i + 1
		}
		return map[string]any{"unionScoreList": rows}, nil
	}
	g := u.Guilds[args.N("unionId")]
	if g == nil || v.Unions[g.ID] == nil || v.Unions[g.ID].Group != v.Unions[own.ID].Group {
		return nil, Deny("six camp union outside current group")
	}
	if op == "getUnionTile" {
		list := []int64{}
		seen := map[int64]bool{}
		for _, tile := range e.Config.Tables["SixCampTile"] {
			if tile.N("mapType") != 1 {
				continue
			}
			id, er := e.sixCampCanonicalTile(tile.N("tid"))
			if er != nil {
				return nil, er
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			state, _, _, er := e.sixCampTileState(shared, actor, id)
			if er != nil {
				return nil, er
			}
			if state.Camp == v.Unions[g.ID].Camp {
				list = append(list, id)
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
		return map[string]any{"tileIds": list}, nil
	}
	if op != "getMemberList" && op != "memberScoreList" && op != "getMemberScoreRank" {
		return nil, Deny("unknown six camp roster")
	}
	type memberScore struct{ ID, Position, Job, Score, Power int64 }
	members := []memberScore{}
	var power int64
	for id, member := range g.Members {
		p := players[member.Account]
		if p == nil || p.ID != id {
			return nil, ErrUnionParticipants
		}
		ledger, er := e.sixCampScoreLedger(p)
		if er != nil {
			return nil, er
		}
		if er = writePrivate(p, "six-camp:score", ledger); er != nil {
			return nil, er
		}
		pos := int64(2)
		job := member.Job
		if id == g.Leader {
			pos = 1
			job = 1
		}
		if e.Config.Get("UnionJob", job) == nil {
			job = 4
		}
		var pwr int64
		for _, kind := range e.Config.Tables["SoldierType"] {
			pwr += Get(p, Key(55099, kind.N("tid")))
		}
		power += pwr
		members = append(members, memberScore{id, pos, job, ledger.Score, pwr})
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].Score != members[j].Score {
			return members[i].Score > members[j].Score
		}
		return members[i].ID < members[j].ID
	})
	list := []any{}
	for index, r := range members {
		if op == "memberScoreList" || op == "getMemberList" {
			list = append(list, map[string]any{"roleId": r.ID, "position": r.Position, "score": r.Score, "fameId": int64(0)})
		} else {
			list = append(list, map[string]any{"playerId": r.ID, "job": r.Job, "score": r.Score, "rank": int64(index + 1)})
		}
	}
	if op == "getMemberScoreRank" {
		return map[string]any{"infoList": list}, nil
	}
	level := g.Level
	if level < 1 {
		level = 1
	}
	return map[string]any{"memberList": list, "unionId": g.ID, "unionName": g.Name, "lv": level, "exp": g.Exp, "flag": g.Flag, "totalFightValue": power}, nil
}
