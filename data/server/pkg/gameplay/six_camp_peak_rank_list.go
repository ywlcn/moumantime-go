package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type SixCampPeakRankRow struct {
	ID, Score int64
	Data      map[string]any
}
type SixCampPeakFinalRanks struct {
	Period          int64
	Personal, Union []SixCampPeakRankRow
	Participants    map[int64]int64
}

func (e *Engine) SixCampPeakRankAccounts(shared *storage.Role) ([]string, error) {
	start, _, _ := e.activityPeriod()
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	out := []string{}
	if roster == nil || roster.Period != start {
		return out, nil
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	entered := map[int64]bool{}
	for _, en := range v.Entered {
		entered[en.Union] = true
	}
	for i, c := range roster.Candidates {
		if i >= 12 {
			break
		}
		g := u.Guilds[c.UnionID]
		if g == nil || !entered[c.UnionID] {
			continue
		}
		if member, ok := g.Members[g.Leader]; ok && member.Account != "" {
			out = append(out, member.Account)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (e *Engine) SixCampPeakRankList(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (*ActivityRankListResult, error) {
	kind := args.N("rankType")
	start, _, _ := e.activityPeriod()
	// The shared sixCamp.Main rank button keeps type147 when TKMapType2
	// selects activity815. Its two rank.list calls are aliases of peak227.
	partition := args.N("bigRankType")
	// Shared PeakPublicityMainView requests the settlement union preview with 0.
	if args.N("activityId") != 815 || (partition != 227 && partition != 147 && !(kind == 2 && partition == 0)) || (kind != 1 && kind != 2) || Get(actor, Key(2004, 1034)) == 0 {
		return nil, Deny("peak rank unavailable")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	if roster == nil || roster.Period != start || roster.FrozenAt == 0 {
		return sixCampEmptyRankList(), nil
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	own := u.ForRole(actor.ID)
	entry, ok := v.Entered[actor.ID]
	if own == nil || !ok || entry.Account != actor.Account || entry.Union != own.ID {
		return sixCampEmptyRankList(), nil
	}
	final, err := readPrivate[*SixCampPeakFinalRanks](shared, "six-camp-peak:final-ranks")
	if err != nil {
		return nil, err
	}
	if final == nil || final.Period != start {
		final = &SixCampPeakFinalRanks{Period: start, Personal: []SixCampPeakRankRow{}, Union: []SixCampPeakRankRow{}, Participants: map[int64]int64{}}
		if len(v.Entered) > 4096 {
			return nil, Deny("peak rank participant limit")
		}
		members := map[int64]int64{}
		camps := map[int64]int64{}
		cityCamps := map[int64]int64{}
		for i, c := range roster.Candidates {
			if i >= 12 {
				break
			}
			camps[int64(101+i)] = c.UnionID
			cityCamps[e.Config.Get("SixCampType", int64(101+i)).N("city")] = int64(101 + i)
			for _, pid := range c.Members {
				members[pid] = c.UnionID
			}
		}
		powers := map[int64]int64{}
		entered := map[int64]bool{}
		for pid, en := range v.Entered {
			guild := u.Guilds[en.Union]
			if guild == nil || members[pid] != en.Union || guild.Members[pid].Account != en.Account {
				continue
			}
			role := players[en.Account]
			if role == nil || role.ID != pid {
				return nil, ErrUnionParticipants
			}
			if Get(role, Key(2004, 1034)) == 0 {
				continue
			}
			military, er := e.sixCampPeakMilitary(role)
			if er != nil {
				return nil, er
			}
			if military.Union != en.Union || military.Camp < 101 || military.Camp > 112 {
				continue
			}
			if military.Merit < 0 || military.Merit > 9007199254740991 {
				return nil, fmt.Errorf("invalid peak merit")
			}
			final.Personal = append(final.Personal, SixCampPeakRankRow{ID: pid, Score: military.Merit, Data: map[string]any{"playerId": pid, "value": strconv.FormatInt(military.Merit, 10)}})
			final.Participants[pid] = en.Union
			entered[en.Union] = true
			for _, t := range e.Config.Tables["SoldierType"] {
				n := max(int64(0), Get(role, Key(55099, t.N("tid"))))
				if n > 9007199254740991-powers[en.Union] {
					return nil, Deny("peak rank power overflow")
				}
				powers[en.Union] += n
			}
		}
		scores := map[int64]int64{}
		seen := map[int64]bool{}
		for _, r := range e.Config.Tables["SixCampTile"] {
			if r.N("mapType") != 2 {
				continue
			}
			id, er := e.sixCampPeakCanonicalTile(r.N("tid"))
			if er != nil {
				return nil, er
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			camp := cityCamps[r.N("city")]
			if tile := v.Tiles[id]; tile != nil {
				camp = tile.Camp
			}
			uid := camps[camp]
			if entered[uid] {
				scores[uid] += sixCampLocalTerritoryForce
			}
		}
		metadata, er := unionMetadataRead(shared)
		if er != nil {
			return nil, er
		}
		for uid := range entered {
			g := u.Guilds[uid]
			leader := g.Members[g.Leader]
			r := players[leader.Account]
			// An absent leader must not fabricate a role card; entered member guilds
			// are represented only when the real current leader is in the transaction.
			if r == nil || r.ID != g.Leader {
				return nil, ErrUnionParticipants
			}
			trophies := []any{}
			counts := map[int64]int64{}
			if m := metadata[uid]; m != nil {
				for _, t := range m.Trophies {
					counts[t.TrophyTid]++
				}
			}
			tids := []int64{}
			for tid := range counts {
				tids = append(tids, tid)
			}
			sort.Slice(tids, func(i, j int) bool { return tids[i] < tids[j] })
			for _, tid := range tids {
				trophies = append(trophies, map[string]any{"tid": tid, "count": counts[tid]})
			}
			name, _ := r.Attributes["7001"].(string)
			final.Union = append(final.Union, SixCampPeakRankRow{ID: uid, Score: scores[uid], Data: map[string]any{"baseData": map[string]any{"unionId": uid, "serverId": Get(r, 1061), "flag": g.Flag, "trophies": trophies, "medalType": []any{}}, "masterId": g.Leader, "masterName": name, "fightValue": powers[uid], "score": scores[uid], "value": strconv.FormatInt(scores[uid], 10)}})
		}
		for _, rows := range [][]SixCampPeakRankRow{final.Personal, final.Union} {
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Score != rows[j].Score {
					return rows[i].Score > rows[j].Score
				}
				return rows[i].ID < rows[j].ID
			})
			for i := range rows {
				rows[i].Data["rank"] = int64(i + 1)
			}
		}
		if e.Sec() >= start+144*3600 {
			if err = writePrivate(shared, "six-camp-peak:final-ranks", final); err != nil {
				return nil, err
			}
		}
	}
	if final.Participants[actor.ID] != own.ID {
		return nil, Deny("peak rank frozen participant required")
	}
	rows := final.Personal
	mine := actor.ID
	if kind == 2 {
		rows = final.Union
		mine = own.ID
	}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyValue: "0", MyRankMsg: "null"}}
	list := []any{}
	for i, r := range rows {
		if r.ID == mine {
			out.RankMsg.MyRank = int64(i + 1)
			out.RankMsg.MyValue = strconv.FormatInt(r.Score, 10)
			raw, er := json.Marshal(r.Data)
			if er != nil {
				return nil, er
			}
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
