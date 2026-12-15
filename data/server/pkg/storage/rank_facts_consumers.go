package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// AgeRankParticipants preserves all configured age ledgers while loading only
// indexed, reached ages on the requested server. The caller adds its actor.
func (s *Store) AgeRankParticipants(server int64, ages []int64, now int64) ([]*Role, error) {
	if len(ages) == 0 {
		return []*Role{}, nil
	}
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		out := []*Role{}
		for _, r := range roles {
			if rankFactNumber(r.Attributes["1061"]) != server {
				continue
			}
			partial := &Role{ID: r.ID, Account: r.Account, Attributes: map[string]any{"1061": server}}
			for _, age := range ages {
				flag, atKey := fmt.Sprint(age*100000+2007), fmt.Sprint(age*100000+6007)
				enabled := rankFactNumber(r.Attributes[flag]) != 0
				at := rankFactNumber(r.Attributes[atKey])
				if enabled && at > 0 && at <= now {
					partial.Attributes[flag] = r.Attributes[flag]
					partial.Attributes[atKey] = at
				}
			}
			if len(partial.Attributes) > 1 {
				out = append(out, partial)
			}
		}
		return out, nil
	}
	if err := s.requireRankingFacts(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	marks, args := rankFactKindArgs("age", ages)
	args = append(args, server, now)
	rows, err := s.db.QueryContext(ctx, `SELECT payload FROM role_rank_facts FORCE INDEX(idx_rank_fact_scope) WHERE kind IN (`+marks+`) AND server_id=? AND period=0 AND eligible=1 AND sort_score>0 AND sort_score<=?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readRankFactRows(rows)
}

// RankSummaryParticipants returns one champion per activity and period, using
// the same score-descending / role-ID-ascending rule as the immutable archive.
func (s *Store) RankSummaryParticipants(server int64, ids []int64, minPeriod, maxPeriod int64) ([]*Role, error) {
	if minPeriod > maxPeriod || len(ids) == 0 {
		return []*Role{}, nil
	}
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		out := []*Role{}
		for _, id := range uniqueFactIDs(ids) {
			key := fmt.Sprintf("activity:%d", id)
			winners := map[int64]*Role{}
			scores := map[int64]int64{}
			for _, r := range roles {
				if rankFactNumber(r.Attributes["1061"]) != server {
					continue
				}
				var p struct {
					Period, Score int64
					Joined        bool
				}
				if len(r.Data[key]) == 0 {
					continue
				}
				if err = json.Unmarshal(r.Data[key], &p); err != nil {
					return nil, err
				}
				if !p.Joined || p.Score <= 0 || p.Period < minPeriod || p.Period > maxPeriod {
					continue
				}
				old := winners[p.Period]
				if old == nil || p.Score > scores[p.Period] || p.Score == scores[p.Period] && r.ID < old.ID {
					winners[p.Period] = &Role{ID: r.ID, Account: r.Account, Attributes: map[string]any{"1061": server}, Data: map[string]json.RawMessage{key: append(json.RawMessage(nil), r.Data[key]...)}}
					scores[p.Period] = p.Score
				}
			}
			periods := []int64{}
			for p := range winners {
				periods = append(periods, p)
			}
			sort.Slice(periods, func(i, j int) bool { return periods[i] < periods[j] })
			for _, p := range periods {
				out = append(out, winners[p])
			}
		}
		return out, nil
	}
	if err := s.requireRankingFacts(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	marks, args := rankFactKindArgs("activity", ids)
	args = append(args, server, minPeriod, maxPeriod)
	rows, err := s.db.QueryContext(ctx, `SELECT f.payload FROM role_rank_facts f FORCE INDEX(idx_rank_fact_scope)
 WHERE f.kind IN (`+marks+`) AND f.server_id=? AND f.period>=? AND f.period<=? AND f.eligible=1 AND f.score>0
 AND NOT EXISTS (SELECT 1 FROM role_rank_facts b FORCE INDEX(idx_rank_fact_scope) WHERE b.kind=f.kind AND b.server_id=f.server_id AND b.period=f.period AND b.eligible=1 AND b.score>0 AND (b.sort_score<f.sort_score OR (b.sort_score=f.sort_score AND b.role_id<f.role_id)))
 ORDER BY f.kind,f.period`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return readRankFactRows(rows)
}

func rankFactKindArgs(prefix string, ids []int64) (string, []any) {
	args := []any{}
	for _, id := range uniqueFactIDs(ids) {
		args = append(args, fmt.Sprintf("%s:%d", prefix, id))
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(args)), ","), args
}

func uniqueFactIDs(ids []int64) []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

type rankFactRows interface {
	Next() bool
	Scan(...any) error
	Err() error
}

func readRankFactRows(rows rankFactRows) ([]*Role, error) {
	out := []*Role{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var r Role
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}
