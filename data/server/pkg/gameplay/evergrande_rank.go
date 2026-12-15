package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

type evergrandeRankUnion struct {
	ID, Score, Leader, Server int64
	Name, LeaderName          string
}
type evergrandeRankBook struct {
	Begin      int64
	Frozen     bool
	Personal   []RankRow
	Unions     []evergrandeRankUnion
	Membership map[int64]int64
}
type evergrandeRankClaims struct {
	Begin   int64
	Claimed map[int64]bool
}

// LocalEvergrandeRank must run with world, cutoff membership and all participant
// roles in one transaction. Settlement freezes before any award is issued.
func (e *Engine) LocalEvergrandeRank(world, unions, actor *storage.Role, roles map[string]*storage.Role, tid int64, op string, args map[string]any) (any, error) {
	if _, err := e.genericDefinition(actor, 865); err != nil {
		return nil, err
	}
	if tid != 1101 && tid != 1102 {
		return nil, Deny("unknown evergrande rank")
	}
	begin, end, show := e.activityPeriod()
	if e.Sec() < begin || e.Sec() >= show {
		return nil, Deny("evergrande rank outside period")
	}
	book, err := readPrivate[evergrandeRankBook](world, "evergrande:rank-settlement:865")
	if err != nil {
		return nil, err
	}
	if book.Begin != begin || !book.Frozen {
		book = evergrandeRankBook{Begin: begin, Personal: []RankRow{}, Unions: []evergrandeRankUnion{}, Membership: map[int64]int64{}}
		snap, er := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
		if er != nil {
			return nil, er
		}
		auction, er := readPrivate[*evergrandeLocalAuction](world, "evergrande:local-auction:865")
		if er != nil {
			return nil, er
		}
		areas := map[int64]int64{}
		if auction != nil && auction.Begin == begin {
			if er = e.settleLocalEvergrande(auction, roles); er != nil {
				return nil, er
			}
			for _, round := range auction.Rounds {
				if round.Settled {
					for _, land := range round.Lands {
						if land.Winner > 0 {
							areas[land.Winner] += e.Config.Get("EvergrandeLand", land.Config).N("area")
						}
					}
				}
			}
			if er = writePrivate(world, "evergrande:local-auction:865", auction); er != nil {
				return nil, er
			}
		}
		if snap.Begin == begin {
			for _, g := range snap.Registry.Guilds {
				if e.UnionServerID(g) != Get(actor, 1061) {
					continue
				}
				leaderName := ""
				for id, m := range g.Members {
					r := roles[m.Account]
					if r == nil || r.ID != id {
						return nil, ErrUnionParticipants
					}
					book.Membership[id] = g.ID
					if id == g.Leader {
						leaderName, _ = r.Attributes["7001"].(string)
					}
					p, er := readPrivate[*evergrandeBusiness](r, "evergrande:local-business:865")
					if er != nil {
						return nil, er
					}
					if p != nil && p.Begin == begin && p.Peak > 0 {
						book.Personal = append(book.Personal, RankRow{ID: id, Score: p.Peak, Param: "0000"})
					}
				}
				if areas[g.ID] > 0 {
					book.Unions = append(book.Unions, evergrandeRankUnion{g.ID, areas[g.ID], g.Leader, e.UnionServerID(g), g.Name, leaderName})
				}
			}
		}
		sort.Slice(book.Personal, func(i, j int) bool {
			a, b := book.Personal[i], book.Personal[j]
			return a.Score > b.Score || a.Score == b.Score && a.ID < b.ID
		})
		for i := range book.Personal {
			book.Personal[i].Rank = int64(i + 1)
		}
		sort.Slice(book.Unions, func(i, j int) bool {
			a, b := book.Unions[i], book.Unions[j]
			return a.Score > b.Score || a.Score == b.Score && a.ID < b.ID
		})
		if e.Sec() >= end {
			book.Frozen = true
			if err = writePrivate(world, "evergrande:rank-settlement:865", book); err != nil {
				return nil, err
			}
		}
	}
	mine, value := int64(0), int64(0)
	if tid == 1101 {
		for _, row := range book.Personal {
			if row.ID == actor.ID {
				mine, value = row.Rank, row.Score
			}
		}
	} else {
		for i, row := range book.Unions {
			if row.ID == book.Membership[actor.ID] {
				mine, value = int64(i+1), row.Score
			}
		}
	}
	claims, err := readPrivate[evergrandeRankClaims](actor, "evergrande:rank-claims:865")
	if err != nil {
		return nil, err
	}
	if claims.Begin != begin {
		claims = evergrandeRankClaims{Begin: begin, Claimed: map[int64]bool{}}
	}
	if claims.Claimed == nil {
		claims.Claimed = map[int64]bool{}
	}
	switch op {
	case "rankState":
		return map[string]any{"myRank": mine, "reward": claims.Claimed[tid]}, nil
	case "getRankReward", "getCommonRankReward":
		prizes := genericRankRewards(mine)
		if !book.Frozen || len(prizes) == 0 || claims.Claimed[tid] {
			return nil, Deny("evergrande rank reward unavailable")
		}
		award := NewAward()
		for _, p := range prizes {
			if err = e.Grant(actor, award, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		claims.Claimed[tid] = true
		if err = writePrivate(actor, "evergrande:rank-claims:865", claims); err != nil {
			return nil, err
		}
		actor.Set(Key(2017, 865*10000+tid), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": mine}, nil
		}
		return award, nil
	case "getRank":
		if tid == 1101 {
			return &RankResult{List: fillActivityDisplayRanks(book.Personal), MyRank: mine, MyValue: value}, nil
		}
		rows := []RankRow{}
		for i, row := range book.Unions {
			rows = append(rows, RankRow{ID: row.ID, Score: row.Score, Rank: int64(i + 1), Param: "0000"})
		}
		return &RankResult{List: rows, MyRank: mine, MyValue: value}, nil
	case "getUnionRankInfo":
		uid, ok := activityNumber(args["unionId"])
		leader, valid := args["onlyLeader"].(bool)
		if !ok || !valid {
			return nil, Deny("invalid evergrande union rank fields")
		}
		rows := []any{}
		for _, row := range book.Personal {
			if book.Membership[row.ID] != uid {
				continue
			}
			if leader {
				isLeader := false
				for _, g := range book.Unions {
					if g.ID == uid && g.Leader == row.ID {
						isLeader = true
					}
				}
				if !isLeader {
					continue
				}
			}
			rows = append(rows, map[string]any{"roleId": row.ID, "score": row.Score})
		}
		return map[string]any{"list": rows}, nil
	case "list":
		if tid == 1102 {
			rows := []socialDisplayRow{}
			for _, g := range book.Unions {
				rows = append(rows, socialDisplayRow{id: g.ID, score: g.Score, data: map[string]any{"baseData": map[string]any{"unionId": g.ID, "name": g.Name, "serverId": g.Server, "flag": 1, "trophies": []any{}, "medalType": []any{}}, "masterId": g.Leader, "masterName": g.LeaderName, "fightValue": g.Score}})
			}
			return socialDisplay(fillActivityUnionDisplay(rows, Get(actor, 1061)), book.Membership[actor.ID])
		}
		list := []ActivityRankListRow{}
		myMsg := "null"
		for _, row := range fillActivityDisplayRanks(book.Personal) {
			v := ActivityRankListRow{row.ID, row.Rank, strconv.FormatInt(row.Score, 10)}
			list = append(list, v)
			if row.ID == actor.ID {
				b, _ := json.Marshal(v)
				myMsg = string(b)
			}
		}
		b, _ := json.Marshal(map[string]any{"rankInfo": list})
		return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: string(b), MyRank: mine, MyValue: strconv.FormatInt(value, 10), MyRankMsg: myMsg}}, nil
	}
	return nil, Deny(fmt.Sprintf("unsupported evergrande rank operation %s", op))
}
