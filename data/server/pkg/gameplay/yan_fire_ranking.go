package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const yanFireRankKey = "yanFire:rank:v1"

type YanFireRankClaims struct {
	Period int64
	Claims map[int64]map[int64]bool
}

func (e *Engine) YanFireActivityRank(shared, actor *storage.Role, op string, activity, kind int64) (any, error) {
	if activity != 813 || kind < 1601 || kind > 1603 || Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("invalid yan fire ranking")
	}
	roster, err := e.yanFireWorld(shared)
	if err != nil {
		return nil, err
	}
	mine := roster.member(actor)
	if mine == nil {
		return nil, Deny("not in frozen roster")
	}
	b, err := e.yanFireBattle(shared, roster.Period)
	if err != nil {
		return nil, err
	}
	e.yanFireSettle(b)
	e.yanFireCombatTick(b)
	if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
		return nil, err
	}
	if err = writePrivate(shared, yanFireKey, roster); err != nil {
		return nil, err
	}
	scores := yanFireCombat(b).Scores
	if e.Sec() >= roster.Period+106*3600 {
		settled, err := e.yanFireSettlement(shared, roster)
		if err != nil {
			return nil, err
		}
		scores = settled.Scores
	}
	totals := map[int64]int64{}
	for _, g := range roster.Unions {
		for pid := range g.Members {
			key := pid
			if kind == 1602 {
				key = g.ID
			} else if kind == 1603 {
				key = g.Camp
			}
			n := scores[pid]
			if n < 0 || totals[key] > 9007199254740991-n {
				return nil, Deny("rank score overflow")
			}
			totals[key] += n
		}
	}
	self := actor.ID
	if kind == 1602 {
		self = mine.ID
	} else if kind == 1603 {
		self = mine.Camp
	}
	list := yanFireSortedScores(totals)
	result := &RankResult{List: list}
	for _, r := range list {
		if r.ID == self {
			result.MyRank = r.Rank
			result.MyValue = r.Score
		}
	}
	w, err := readPrivate[*YanFireRankClaims](shared, yanFireRankKey)
	if err != nil {
		return nil, err
	}
	if w == nil || w.Period != roster.Period {
		w = &YanFireRankClaims{Period: roster.Period, Claims: map[int64]map[int64]bool{}}
	}
	if w.Claims[actor.ID] == nil {
		w.Claims[actor.ID] = map[int64]bool{}
	}
	claimed := w.Claims[actor.ID][kind]
	actor.Set(Key(2017, 813*10000+kind), claimed)
	switch op {
	case "getRank":
		return result, nil
	case "rankState":
		return map[string]any{"myRank": result.MyRank, "reward": claimed}, nil
	case "getRankReward", "getCommonRankReward":
		if e.Sec() < roster.Period+107*3600 || e.Sec() >= roster.Period+7*86400 || specialRankAmount(yanFireRankCatalogKey(kind), result.MyRank) == 0 || claimed {
			return nil, Deny("rank reward not eligible or already claimed")
		}
		// Frozen actual roster membership qualifies the guild/camp rewards; personal
		// rank still requires actual positive battle merit.
		award := NewAward()
		if err = e.Grant(actor, award, 101000, specialRankAmount(yanFireRankCatalogKey(kind), result.MyRank)); err != nil {
			return nil, err
		}
		w.Claims[actor.ID][kind] = true
		actor.Set(Key(2017, 813*10000+kind), true)
		if err = writePrivate(shared, yanFireRankKey, w); err != nil {
			return nil, err
		}
		if err = writePrivate(shared, yanFireKey, roster); err != nil {
			return nil, err
		}
		if op == "getCommonRankReward" {
			return map[string]any{"awardData": award, "myRank": result.MyRank}, nil
		}
		return award, nil
	}
	return nil, Deny("unknown activity rank operation")
}
func yanFireRankCatalogKey(kind int64) string {
	if kind == 1601 {
		return "YanPlayer"
	}
	if kind == 1602 {
		return "YanUnion"
	}
	return "YanCamp"
}
func YanFireRankConfig() []any {
	rows := []any{}
	for _, kind := range []int64{1601, 1602, 1603} {
		for i, t := range specialActivities.RankTiers[yanFireRankCatalogKey(kind)] {
			rows = append(rows, map[string]any{"activityId": int64(813), "id": kind*100 + int64(i+1), "type": kind, "title": "功勋排行", "desc": "", "rewards": fmt.Sprintf("101000=%d", t[2]), "masterRewards": "", "params": fmt.Sprintf("%d|%d|0|0", t[0], t[1])})
		}
	}
	return rows
}
