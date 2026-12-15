package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) SixCampPeakMemberRank(shared, actor *storage.Role, players map[string]*storage.Role, args gameconfig.Row) (any, error) {
	if _, err := e.SixCampPeakRankList(shared, actor, players, gameconfig.Row{"activityId": args.N("activityId"), "rankType": 1, "bigRankType": 227}); err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	uid := args.N("unionId")
	g := u.Guilds[uid]
	if g == nil {
		return nil, Deny("peak member target unavailable")
	}
	roster, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return nil, err
	}
	allowed := map[int64]bool{}
	for i, c := range roster.Candidates {
		if i >= 12 {
			break
		}
		if c.UnionID == uid {
			for _, id := range c.Members {
				allowed[id] = true
			}
		}
	}
	if len(allowed) == 0 {
		return nil, Deny("peak member target outside group")
	}
	v, err := e.sixCampPeakMap(shared)
	if err != nil {
		return nil, err
	}
	final, err := readPrivate[*SixCampPeakFinalRanks](shared, "six-camp-peak:final-ranks")
	if err != nil {
		return nil, err
	}
	frozen := final != nil && final.Period == start
	scores := map[int64]int64{}
	if frozen {
		for _, r := range final.Personal {
			if final.Participants[r.ID] == uid {
				scores[r.ID] = r.Score
			}
		}
	}
	type row struct{ id, job, score int64 }
	rows := []row{}
	for pid, member := range g.Members {
		entry, entered := v.Entered[pid]
		if !allowed[pid] || !entered || entry.Account != member.Account || entry.Union != uid {
			continue
		}
		role := players[member.Account]
		if role == nil || role.ID != pid {
			return nil, ErrUnionParticipants
		}
		if Get(role, Key(2004, 1034)) == 0 {
			continue
		}
		var score int64
		if frozen {
			n, ok := scores[pid]
			if !ok {
				continue
			}
			score = n
		} else {
			m, er := e.sixCampPeakMilitary(role)
			if er != nil {
				return nil, er
			}
			if m.Union != uid {
				continue
			}
			score = m.Merit
		}
		job := member.Job
		if pid == g.Leader {
			job = 1
		}
		if e.Config.Get("UnionJob", job) == nil {
			job = 4
		}
		rows = append(rows, row{pid, job, score})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].score != rows[j].score {
			return rows[i].score > rows[j].score
		}
		return rows[i].id < rows[j].id
	})
	list := []any{}
	for i, r := range rows {
		list = append(list, map[string]any{"playerId": r.id, "job": r.job, "score": r.score, "rank": int64(i + 1)})
	}
	return map[string]any{"infoList": list}, nil
}
