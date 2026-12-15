package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const UnionDuelActivityID int64 = 862
const unionDuelLedgerKey = "union-duel:ledger:862"

// UnionDuelLedger is written by authoritative activity scheduling and score
// settlement. It must never be constructed from an enter or reward request.
// There are intentionally no default schedules, thresholds or reward amounts.
type UnionDuelLedger struct {
	Begin, End, ShowEnd, LockAt int64
	Server                      int64
	Days                        []UnionDuelDay
	Members                     map[int64]UnionDuelMember
	Boxes                       []UnionDuelBox
}

type UnionDuelDay struct {
	Begin, End  int64
	Scores      map[int64]int64
	UnionScores map[int64]int64
	// Live daily ranks are supplied by the authoritative paired-alliance ranker.
	// Settled reward positions below remain separate from the live query.
	PersonRanks map[int64]int64
	// Rank results and rewards are the settled authoritative daily result,
	// avoiding an invented tie-break rule or a client-supplied ranking.
	Ranking map[int64]UnionDuelRanking
	Settled bool
}

type UnionDuelMember struct {
	Account      string
	Union, Enemy int64
	Job          int64
}

type UnionDuelRanking struct {
	Rank    int64
	Rewards []UnionDuelReward
}

type UnionDuelReward struct{ Item, Count int64 }
type UnionDuelBox struct {
	Day, NeedPersonScore, NeedGroupScore int64
	Rewards                              []UnionDuelReward
}

type unionDuelClaims struct {
	Begin int64
	Used  map[int64]int64
	Ranks map[int64]bool
}

func (e *Engine) unionDuelLedger(world, actor *storage.Role, allowLock bool) (UnionDuelLedger, error) {
	l, err := readPrivate[UnionDuelLedger](world, unionDuelLedgerKey)
	if err != nil {
		return l, err
	}
	start := l.Begin
	if allowLock {
		start = l.LockAt
	}
	if Get(actor, Key(2004, 8009)) == 0 || l.Server <= 0 || Get(actor, 1061) != l.Server || l.Begin <= 0 || l.LockAt != l.Begin-900 || l.End <= l.Begin || l.ShowEnd < l.End || e.Sec() < start || e.Sec() >= l.ShowEnd || len(l.Days) == 0 {
		return l, Deny("union duel authoritative schedule unavailable")
	}
	last := l.Begin
	for _, d := range l.Days {
		if d.Begin < last || d.End <= d.Begin || d.End > l.End || d.Scores == nil || d.UnionScores == nil {
			return l, Deny("union duel daily ledger unavailable")
		}
		last = d.End
	}
	m, ok := l.Members[actor.ID]
	if !ok || m.Account != actor.Account || m.Union <= 0 {
		return l, Deny("union duel locked membership required")
	}
	for _, b := range l.Boxes {
		if b.Day < 1 || b.Day > int64(len(l.Days)) || b.NeedPersonScore < 0 || b.NeedGroupScore <= 0 || len(b.Rewards) == 0 {
			return l, Deny("union duel box configuration unavailable")
		}
		for _, r := range b.Rewards {
			if r.Count <= 0 || r.Count > 9007199254740991 || e.Config.Get("Item", r.Item) == nil {
				return l, Deny("union duel box reward unavailable")
			}
		}
	}
	return l, nil
}

// UnionDuelRewards implements native enter and the two reward commands over a
// frozen roster and real score ledger. The surrounding storage transaction owns
// both world and actor, so concurrent claims cannot duplicate awards.
func (e *Engine) UnionDuelRewards(world, actor *storage.Role, op string, activityID int64) (any, error) {
	if activityID != UnionDuelActivityID {
		return nil, Deny("unknown union duel activity")
	}
	if op == "applyRankDetail" || op == "groupRank" {
		return e.UnionDuelQuery(world, actor, op)
	}
	l, err := e.unionDuelLedger(world, actor, false)
	if err != nil {
		return nil, err
	}
	m := l.Members[actor.ID]
	p, err := readPrivate[unionDuelClaims](actor, unionDuelLedgerKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != l.Begin {
		p = unionDuelClaims{Begin: l.Begin}
	}
	if p.Used == nil {
		p.Used = map[int64]int64{}
	}
	if p.Ranks == nil {
		p.Ranks = map[int64]bool{}
	}
	day := int64(0)
	for i, d := range l.Days {
		if e.Sec() >= d.Begin {
			day = int64(i + 1)
		}
	}
	if day == 0 {
		return nil, Deny("union duel daily stage unavailable")
	}
	d := l.Days[day-1]
	if d.Scores[actor.ID] < 0 || d.UnionScores[m.Union] < 0 {
		return nil, Deny("invalid union duel score ledger")
	}
	lastDay := int64(0)
	for i, d := range l.Days {
		if d.End <= e.Sec() && d.Settled {
			lastDay = int64(i + 1)
		}
	}
	view := func() map[string]any {
		rank := int64(0)
		have := false
		if lastDay > 0 && m.Enemy > 0 {
			r, ok := l.Days[lastDay-1].Ranking[actor.ID]
			rank = r.Rank
			have = ok && r.Rank > 0 && len(r.Rewards) > 0 && !p.Ranks[lastDay]
		}
		return map[string]any{"unionId": m.Union, "haveEnemy": m.Enemy > 0, "beUsedScore": p.Used[day], "unionScore": d.UnionScores[m.Union], "haveReward": have, "rewardRanking": rank}
	}
	var out any
	switch op {
	case "enter":
		out = view()
	case "personTodayRank":
		if m.Enemy <= 0 {
			return nil, Deny("union duel daily rank requires matched alliance")
		}
		rank, known := d.PersonRanks[actor.ID]
		if rank < 0 || (!known && d.Scores[actor.ID] > 0) {
			return nil, Deny("union duel live daily ranking unavailable")
		}
		out = map[string]any{"myRank": rank, "myValue": d.Scores[actor.ID]}
	case "getGroupReward":
		if e.Sec() >= d.End || e.Sec() >= l.End {
			return nil, Deny("union duel daily boxes closed")
		}
		boxes := append([]UnionDuelBox(nil), l.Boxes...)
		sort.Slice(boxes, func(i, j int) bool { return boxes[i].NeedGroupScore < boxes[j].NeedGroupScore })
		award := NewAward()
		seen := map[int64]bool{}
		for _, b := range boxes {
			if b.Day != day {
				continue
			}
			if seen[b.NeedGroupScore] {
				return nil, Deny("ambiguous union duel box threshold")
			}
			seen[b.NeedGroupScore] = true
			if b.NeedGroupScore <= p.Used[day] {
				continue
			}
			if d.Scores[actor.ID] < b.NeedPersonScore || d.UnionScores[m.Union] < b.NeedGroupScore {
				break
			}
			for _, r := range b.Rewards {
				if err = e.Grant(actor, award, r.Item, r.Count); err != nil {
					return nil, err
				}
			}
			p.Used[day] = b.NeedGroupScore
		}
		if len(award.IDs) == 0 {
			return nil, Deny("union duel box conditions unmet or already claimed")
		}
		out = map[string]any{"msg": view(), "reward": award}
	case "getLastRankingReward":
		if m.Enemy <= 0 || lastDay == 0 || p.Ranks[lastDay] {
			return nil, Deny("union duel daily ranking reward unavailable")
		}
		r, ok := l.Days[lastDay-1].Ranking[actor.ID]
		if !ok || r.Rank <= 0 || len(r.Rewards) == 0 {
			return nil, Deny("union duel settled ranking unavailable")
		}
		award := NewAward()
		for _, v := range r.Rewards {
			if v.Count <= 0 || v.Count > 9007199254740991 || e.Config.Get("Item", v.Item) == nil {
				return nil, Deny("invalid union duel ranking reward")
			}
			if err = e.Grant(actor, award, v.Item, v.Count); err != nil {
				return nil, err
			}
		}
		p.Ranks[lastDay] = true
		out = map[string]any{"ranking": r.Rank, "reward": award}
	default:
		return nil, Deny(fmt.Sprintf("unsupported union duel reward operation %s", op))
	}
	actor.Set(1306, activityID)
	actor.Set(11306, m.Union)
	for i, d := range l.Days {
		actor.Set(Key(3306, int64(i+1)), d.Scores[actor.ID])
		actor.Set(Key(4306, int64(i+1)), d.UnionScores[m.Union])
	}
	if err = writePrivate(actor, unionDuelLedgerKey, p); err != nil {
		return nil, err
	}
	return out, nil
}
