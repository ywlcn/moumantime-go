package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

const SonOfGodsActivityID int64 = 851

type sonOfGodsState struct {
	Period, Current, Toggled int64
	Scores                   map[int64]int64
	Reward                   bool
}

func (e *Engine) sonOfGodsState(r *storage.Role) (sonOfGodsState, error) {
	s, err := readPrivate[sonOfGodsState](r, "son-of-gods:v1")
	if err != nil {
		return s, err
	}
	period, _, _ := e.activityPeriod()
	if s.Period != period {
		s = sonOfGodsState{Period: period, Scores: map[int64]int64{}}
	}
	if s.Scores == nil {
		s.Scores = map[int64]int64{}
	}
	return s, nil
}
func (e *Engine) SonOfGodsProject(r *storage.Role) error {
	if Get(r, Key(2004, 5057)) == 0 {
		return nil
	}
	s, err := e.sonOfGodsState(r)
	if err != nil {
		return err
	}
	if e.activityOpen() {
		for _, god := range e.Config.Tables["EgyptGod"] {
			rank := god.N("act_rank")
			if rank >= 601 && rank <= 609 {
				s.Scores[rank] = Get(r, Key(13113, god.N("tid")))
			}
		}
	}
	if err = writePrivate(r, "son-of-gods:v1", s); err != nil {
		return err
	}
	p, err := e.activityProgress(r, 851)
	if err != nil {
		return err
	}
	p.Score = s.Scores[s.Current]
	p.Progress[1] = 0
	for _, score := range s.Scores {
		p.Progress[1] = max(p.Progress[1], score)
	}
	return saveActivityProgress(r, 851, p)
}
func (e *Engine) sonOfGodsRanks(actor *storage.Role, roles []*storage.Role, rank int64) ([]RankRow, int64, int64, int64, error) {
	period, _, _ := e.activityPeriod()
	rows := []RankRow{}
	seen := map[int64]bool{}
	members := int64(0)
	mine := int64(0)
	value := int64(0)
	for _, r := range append([]*storage.Role{actor}, roles...) {
		if r == nil || r.ID <= 0 || strings.HasPrefix(r.Account, "\x00") || seen[r.ID] || Get(r, 1061) != Get(actor, 1061) {
			continue
		}
		seen[r.ID] = true
		s, err := readPrivate[sonOfGodsState](r, "son-of-gods:v1")
		if err != nil {
			return nil, 0, 0, 0, err
		}
		if s.Period != period || s.Current != rank {
			continue
		}
		members++
		score := s.Scores[rank]
		if r.ID == actor.ID {
			value = score
		}
		if score > 0 {
			rows = append(rows, RankRow{ID: r.ID, Score: score, Param: "0000"})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score == rows[j].Score {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Score > rows[j].Score
	})
	for i := range rows {
		rows[i].Rank = int64(i + 1)
		if rows[i].ID == actor.ID {
			mine = rows[i].Rank
		}
	}
	return rows, mine, value, members, nil
}
func (e *Engine) SonOfGods(r *storage.Role, roles []*storage.Role, op string, rank int64) (any, error) {
	if _, err := e.genericDefinition(r, 851); err != nil {
		return nil, err
	}
	if err := e.SonOfGodsProject(r); err != nil {
		return nil, err
	}
	s, err := e.sonOfGodsState(r)
	if err != nil {
		return nil, err
	}
	locked := e.Sec() >= s.Period+6*86400
	if op == "toggle" {
		if !e.activityOpen() || locked || rank < 601 || rank > 609 || s.Scores[rank] <= 0 || rank == s.Current || s.Toggled > 0 && e.Sec() < s.Toggled+60 {
			return nil, Deny("god worship selection unavailable")
		}
		s.Current = rank
		s.Toggled = e.Sec()
		if err = writePrivate(r, "son-of-gods:v1", s); err != nil {
			return nil, err
		}
		if err = e.SonOfGodsProject(r); err != nil {
			return nil, err
		}
	} else if op != "enter" {
		return nil, Deny("unknown god operation")
	}
	scores := map[int64]int64{}
	tops := map[int64][]int64{}
	statistics := map[int64]int64{}
	for rank := int64(601); rank <= 609; rank++ {
		scores[rank] = s.Scores[rank]
		list, _, _, n, er := e.sonOfGodsRanks(r, roles, rank)
		if er != nil {
			return nil, er
		}
		statistics[rank] = n
		tops[rank] = []int64{}
		if len(list) > 0 {
			tops[rank] = []int64{list[0].ID, list[0].Score}
		}
	}
	return map[string]any{"rank": scores, "current": s.Current, "toggled": s.Toggled * 1000, "locked": locked, "rankInfo": tops, "statistics": statistics}, nil
}
func (e *Engine) SonOfGodsRank(r *storage.Role, roles []*storage.Role, op string, args map[string]any) (any, error) {
	if _, err := e.genericDefinition(r, 851); err != nil {
		return nil, err
	}
	field := "rankTid"
	if op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	rank, ok := activityNumber(args[field])
	if !ok || rank < 601 || rank > 609 {
		return nil, Deny("invalid god ranking")
	}
	if raw, exists := args["param"]; exists && raw != nil {
		if n, ok := activityNumber(raw); !ok || n != 0 {
			return nil, Deny("unsupported god partition")
		}
	}
	s, err := e.sonOfGodsState(r)
	if err != nil {
		return nil, err
	}
	rows, mine, value, _, err := e.sonOfGodsRanks(r, roles, rank)
	if err != nil {
		return nil, err
	}
	switch op {
	case "getRank":
		if raw, ok := args["count"]; ok {
			n, valid := activityNumber(raw)
			if !valid || n < 1 || n > 200 {
				return nil, Deny("invalid god rank count")
			}
			if int(n) < len(rows) {
				rows = rows[:n]
			}
		}
		return &RankResult{List: fillActivityDisplayRanks(rows), MyRank: mine, MyValue: value}, nil
	case "rankState":
		return map[string]any{"myRank": mine, "reward": s.Reward && s.Current == rank}, nil
	case "getRankReward", "getCommonRankReward":
		if e.activityOpen() || s.Reward || rank != s.Current || mine < 1 || mine > 100 {
			return nil, Deny("god rank reward unavailable")
		}
		award := NewAward()
		for _, prize := range genericRankRewards(mine) {
			if err = e.Grant(r, award, prize.Item, prize.Count); err != nil {
				return nil, err
			}
		}
		s.Reward = true
		if err = writePrivate(r, "son-of-gods:v1", s); err != nil {
			return nil, err
		}
		r.Set(Key(2017, 851*10000+rank), true)
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": mine}, nil
		}
		return award, nil
	}
	return nil, Deny(fmt.Sprintf("unsupported god rank operation %s", op))
}
func (e *Engine) SonOfGodsRankList(r *storage.Role, roles []*storage.Role, rank int64) (*ActivityRankListResult, error) {
	if rank == 1 {
		s, err := e.sonOfGodsState(r)
		if err != nil {
			return nil, err
		}
		rank = s.Current
	}
	raw, err := e.SonOfGodsRank(r, roles, "getRank", map[string]any{"rankTid": rank})
	if err != nil {
		return nil, err
	}
	result := raw.(*RankResult)
	list := []ActivityRankListRow{}
	out := &ActivityRankListResult{RankMsg: ActivityRankMessage{MyRank: result.MyRank, MyValue: fmt.Sprint(result.MyValue), MyRankMsg: "null"}}
	for _, row := range result.List {
		v := ActivityRankListRow{PlayerID: row.ID, Rank: row.Rank, Value: fmt.Sprint(row.Score)}
		if row.ID == r.ID {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			out.RankMsg.MyRankMsg = string(b)
		}
		if len(list) < 100 {
			list = append(list, v)
		}
	}
	b, err := json.Marshal(map[string]any{"rankInfo": list})
	out.RankMsg.RankList = string(b)
	return out, err
}
