package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

// Exploration rankings read the same shared world as movement and combat.
// The frozen book contains only real participants; display robots are appended
// after eligibility is computed and never enter the book or claim ledger.
type explorationRankBook struct {
	Begin      int64
	Frozen     bool
	Personal   []RankRow
	Groups     []explorationRankGroup
	Accounts   map[int64]string
	Membership map[int64]int64
}
type explorationRankGroup struct {
	ID, Score, Passed int64
	Data              map[string]any
}

// The native FiveHill enterAct page remains available during its claim window.
// It must not start a fresh journey or enlist new members after play ends.
func (e *Engine) FiveHillSettledRankEntry(world, unions, actor *storage.Role) (any, bool, error) {
	_, end, _ := e.activityPeriod()
	if e.Sec() < end {
		return nil, false, nil
	}
	out := map[string]any{"score": int64(0), "unionScore": int64(0), "rank": int64(0), "unionRank": int64(0), "unionId": int64(0), "rankPersonRewardTime": int64(0), "rankUnionRewardTime": int64(0)}
	for _, tid := range []int64{1, 2} {
		v, err := e.ExplorationRank(world, unions, actor, 863, tid, "rankState", nil)
		if err != nil {
			return nil, true, err
		}
		s := v.(map[string]any)
		prefix := "rank"
		score := "score"
		claim := "rankPersonRewardTime"
		if tid == 2 {
			prefix = "unionRank"
			score = "unionScore"
			claim = "rankUnionRewardTime"
		}
		out[prefix] = s["myRank"]
		n, _ := strconv.ParseInt(s["myValue"].(string), 10, 64)
		out[score] = n
		if s["reward"] == true {
			out[claim] = end
		}
	}
	book, err := readPrivate[explorationRankBook](world, "exploration:rank-book:863")
	if err != nil {
		return nil, true, err
	}
	team := book.Membership[actor.ID]
	if team > 0 && team%2 == 0 {
		out["unionId"] = team / 2
	}
	return out, true, nil
}

func (e *Engine) ExplorationRank(world, unions, actor *storage.Role, id, tid int64, op string, args map[string]any) (any, error) {
	unlock, personal, group := int64(5037), int64(1), int64(2)
	if id == 867 {
		unlock, personal, group = 8030, 2802, 2801
	} else if id != 863 {
		return nil, Deny("unsupported exploration rank")
	}
	if Get(actor, Key(2004, unlock)) == 0 || actor.ID <= 0 || actor.Account == "" {
		return nil, Deny("exploration ranking locked")
	}
	if id == 863 && tid == 406 {
		tid = personal
	}
	if tid != personal && tid != group && !(id == 863 && tid == 5 && op == "list") {
		return nil, Deny("unknown exploration rank type")
	}
	begin, end, show := e.activityPeriod()
	if e.Sec() < begin || e.Sec() >= show {
		return nil, Deny("exploration rank outside period")
	}
	key := fmt.Sprintf("exploration:rank-book:%d", id)
	book, err := readPrivate[explorationRankBook](world, key)
	if err != nil {
		return nil, err
	}
	if book.Begin != begin || !book.Frozen {
		book = explorationRankBook{Begin: begin, Personal: []RankRow{}, Groups: []explorationRankGroup{}, Accounts: map[int64]string{}, Membership: map[int64]int64{}}
		if id == 863 {
			a, er := readPrivate[FiveHillArena](world, fiveHillArenaKey)
			if er != nil {
				return nil, er
			}
			social, er := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
			if er != nil {
				return nil, er
			}
			guilds, er := ReadUnions(unions)
			if er != nil {
				return nil, er
			}
			scores := map[int64]int64{}
			if a.Begin == begin && social.Begin == begin {
				for pid, p := range a.Players {
					m, ok := social.Members[pid]
					if p == nil || !ok || p.Account != m.Account || p.ID != pid || pid <= 0 {
						continue
					}
					book.Accounts[pid] = p.Account
					book.Membership[pid] = m.Team
					score := max(int64(0), p.Score)
					if score > 0 {
						book.Personal = append(book.Personal, RankRow{ID: pid, Score: score, Param: "0000"})
						if m.Team%2 == 0 {
							scores[m.Team] += score
						}
					}
				}
				for team, score := range scores {
					g := guilds.Guilds[team/2]
					if g == nil {
						continue
					}
					name := ""
					if leader := a.Players[g.Leader]; leader != nil {
						name = leader.Name
					}
					book.Groups = append(book.Groups, explorationRankGroup{ID: team, Score: score, Data: map[string]any{"baseData": map[string]any{"unionId": g.ID, "name": g.Name, "serverId": Get(actor, 1061), "flag": g.Flag, "trophies": []any{}, "medalType": []any{}}, "masterId": g.Leader, "masterName": name, "fightValue": score}})
				}
			}
		} else {
			p, er := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
			if er != nil {
				return nil, er
			}
			if p.Begin == begin {
				for pid, u := range p.Users {
					if u == nil || pid <= 0 || u.Account == "" {
						continue
					}
					book.Accounts[pid] = u.Account
					book.Membership[pid] = u.Team
					if u.Score > 0 {
						book.Personal = append(book.Personal, RankRow{ID: pid, Score: u.Score, Param: "0000"})
					}
				}
				for team, g := range p.Teams {
					if g == nil || len(g.Members) == 0 {
						continue
					}
					passed := int64(0)
					for _, c := range g.Chapters {
						if c != nil && westLandDone(c) {
							passed++
						}
					}
					if passed == 0 && g.TotalScore <= 0 {
						continue
					}
					members := []any{}
					ids := []int64{}
					for pid, account := range g.Members {
						if book.Accounts[pid] == account && book.Membership[pid] == team {
							ids = append(ids, pid)
						}
					}
					sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
					for _, pid := range ids {
						members = append(members, map[string]any{"roleId": pid, "name": p.Users[pid].Name, "serverId": p.Users[pid].Server})
					}
					if len(members) == 0 {
						continue
					}
					book.Groups = append(book.Groups, explorationRankGroup{ID: team, Score: g.TotalScore, Passed: passed, Data: map[string]any{"teamNo": team, "teamName": g.Name, "members": members, "passedChapterNum": passed, "totalScore": g.TotalScore}})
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
		sort.Slice(book.Groups, func(i, j int) bool {
			a, b := book.Groups[i], book.Groups[j]
			return a.Passed > b.Passed || a.Passed == b.Passed && (a.Score > b.Score || a.Score == b.Score && a.ID < b.ID)
		})
		if e.Sec() >= end {
			book.Frozen = true
			if err = writePrivate(world, key, book); err != nil {
				return nil, err
			}
		}
	}
	own := book.Accounts[actor.ID] == actor.Account
	mine, value := int64(0), int64(0)
	myValue := "0"
	if tid == personal {
		for _, r := range book.Personal {
			if own && r.ID == actor.ID {
				mine, value = r.Rank, r.Score
			}
		}
		myValue = strconv.FormatInt(value, 10)
	} else {
		if id == 867 {
			myValue = "0_0"
		}
		for i, r := range book.Groups {
			if own && r.ID == book.Membership[actor.ID] {
				mine, value = int64(i+1), r.Score
				myValue = strconv.FormatInt(value, 10)
				if id == 867 {
					myValue = fmt.Sprintf("%d_%d", r.Passed, r.Score)
				}
			}
		}
	}
	claimKey := fmt.Sprintf("exploration:rank-claims:%d", id)
	claims, err := readPrivate[evergrandeRankClaims](actor, claimKey)
	if err != nil {
		return nil, err
	}
	if claims.Begin != begin || claims.Claimed == nil {
		claims = evergrandeRankClaims{Begin: begin, Claimed: map[int64]bool{}}
	}
	switch op {
	case "rankState":
		return map[string]any{"myRank": mine, "myValue": myValue, "reward": claims.Claimed[tid]}, nil
	case "getRankReward", "getCommonRankReward":
		prizes := genericRankRewards(mine)
		if !book.Frozen || !own || claims.Claimed[tid] || len(prizes) == 0 {
			return nil, Deny("exploration rank reward unavailable")
		}
		award := NewAward()
		for _, p := range prizes {
			if err = e.Grant(actor, award, p.Item, p.Count); err != nil {
				return nil, err
			}
		}
		claims.Claimed[tid] = true
		if err = writePrivate(actor, claimKey, claims); err != nil {
			return nil, err
		}
		actor.Set(Key(2017, id*10000+tid), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": mine}, nil
		}
		return award, nil
	case "getUnionRankInfo":
		uid, valid := activityNumber(args["unionId"])
		onlyLeader, leaderValid := args["onlyLeader"].(bool)
		if !valid || !leaderValid {
			return nil, Deny("invalid rank group")
		}
		if id == 863 {
			uid *= 2
		}
		list := []any{}
		leaderID := int64(0)
		for _, g := range book.Groups {
			if g.ID == uid {
				leaderID, _ = activityNumber(g.Data["masterId"])
			}
		}
		for _, r := range book.Personal {
			if book.Membership[r.ID] == uid && (!onlyLeader || r.ID == leaderID) {
				list = append(list, map[string]any{"roleId": r.ID, "score": r.Score})
			}
		}
		return map[string]any{"list": list}, nil
	case "getRank":
		rows := book.Personal
		if tid == group {
			rows = []RankRow{}
			for i, g := range book.Groups {
				rows = append(rows, RankRow{ID: g.ID, Score: g.Score, Rank: int64(i + 1), Param: "0000"})
			}
		} else {
			rows = fillActivityDisplayRanks(rows)
		}
		return &RankResult{List: rows, MyRank: mine, MyValue: value}, nil
	case "list":
		if tid == group && id == 863 {
			rows := []socialDisplayRow{}
			for _, g := range book.Groups {
				rows = append(rows, socialDisplayRow{id: g.ID, score: g.Score, data: g.Data})
			}
			return socialDisplay(fillActivityUnionDisplay(rows, Get(actor, 1061)), book.Membership[actor.ID])
		}
		list := []any{}
		if tid == group {
			for i, g := range book.Groups {
				g.Data["rank"] = int64(i + 1)
				g.Data["value"] = fmt.Sprintf("%d_%d", g.Passed, g.Score)
				list = append(list, g.Data)
			}
			last := int64(0)
			if len(book.Groups) > 0 {
				last = book.Groups[len(book.Groups)-1].Score
			}
			for i := 0; len(list) < activityRankCatalog.DisplaySize; i++ {
				score := displayRobotScore(i, last, len(book.Groups) > 0)
				list = append(list, map[string]any{"teamNo": activityRankCatalog.UnionIdBase - int64(i), "teamName": activityRankCatalog.UnionNames[i], "rank": len(list) + 1, "value": fmt.Sprintf("0_%d", score), "passedChapterNum": 0, "totalScore": score, "members": []any{map[string]any{"roleId": activityDisplayRobot(i), "name": activityRankCatalog.LeaderNames[i]}}})
			}
		} else {
			rows := book.Personal
			if tid == 5 {
				rows = []RankRow{}
				for _, r := range book.Personal {
					if own && book.Membership[r.ID] == book.Membership[actor.ID] {
						rows = append(rows, r)
					}
				}
			} else {
				rows = fillActivityDisplayRanks(rows)
			}
			for i, r := range rows {
				list = append(list, ActivityRankListRow{PlayerID: r.ID, Rank: int64(i + 1), Value: strconv.FormatInt(r.Score, 10)})
			}
		}
		b, _ := json.Marshal(map[string]any{"rankInfo": list})
		return &ActivityRankListResult{RankMsg: ActivityRankMessage{RankList: string(b), MyRank: mine, MyValue: myValue, MyRankMsg: "null"}}, nil
	}
	return nil, Deny("unsupported exploration rank operation")
}
