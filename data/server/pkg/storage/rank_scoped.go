package storage

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
)

type rankingIndexProbe struct {
	once    sync.Once
	present bool
	err     error
}

func (s *Store) SageRankingParticipants(server int64, p RankingProjection) ([]*Role, error) {
	filter := func(r *Role) bool {
		sid, _ := r.Attributes["1061"].(float64)
		_, exists := r.Data["sage:titles"]
		return int64(sid) == server && exists
	}
	where := ` AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."1061"')) AS SIGNED)=? AND JSON_CONTAINS_PATH(payload,'one','$.data."sage:titles"')`
	if s.db != nil {
		indexed, err := s.rankingIndexExists("idx_rank_sage_titles")
		if err != nil {
			return nil, err
		}
		if indexed {
			where = " AND rank_server=? AND rank_sage_titles=1"
		}
	}
	return s.freshRankingProjection(p, filter, where, []any{server})
}

func (s *Store) rankingIndexExists(name string) (bool, error) {
	value, _ := s.rankingIndexes.LoadOrStore(name, &rankingIndexProbe{})
	probe := value.(*rankingIndexProbe)
	probe.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var count int
		probe.err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='roles' AND index_name=?", name).Scan(&count)
		probe.present = count > 0
	})
	if probe.err != nil {
		s.rankingIndexes.CompareAndDelete(name, probe)
	}
	return probe.present, probe.err
}

// ServerRoleIdentities preserves offline/login-inflight push recipients while
// reading only the requested server's identities, never unrelated role data.
func (s *Store) ServerRoleIdentities(server int64) ([]*Role, error) {
	if s.db == nil {
		rows, err := s.FreshRankingProjection(RankingProjection{Attributes: []string{"1061"}})
		if err != nil {
			return nil, err
		}
		out := []*Role{}
		for _, r := range rows {
			n, _ := r.Attributes["1061"].(float64)
			if int64(n) == server {
				out = append(out, r)
			}
		}
		return out, nil
	}
	indexed, err := s.rankingIndexExists("idx_rank_server")
	if err != nil {
		return nil, err
	}
	column := `CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."1061"')) AS SIGNED)`
	if indexed {
		column = "rank_server"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, "SELECT role_id, JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')) FROM roles WHERE "+column+"=? AND role_id>0", server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Role{}
	for rows.Next() {
		r := &Role{Attributes: map[string]any{"1061": server}}
		if err = rows.Scan(&r.ID, &r.Account); err != nil {
			return nil, err
		}
		if r.Account != "" && !strings.HasPrefix(r.Account, "\x00") {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// RocketPioneers returns at most the configured local cap of 30 candidates.
// A negative-score generated column allows a MySQL 5.7 ascending range index
// to implement score descending / role ID ascending without a whole-server sort.
func (s *Store) RocketPioneers(server, period int64) ([]*Role, error) {
	if s.db == nil {
		roles, err := s.FreshRankingProjection(RankingProjection{Attributes: []string{"1061", "7001", "803402004"}, Data: []string{"rocket-qualification:v1"}})
		if err != nil {
			return nil, err
		}
		out := []*Role{}
		scores := map[int64]int64{}
		for _, r := range roles {
			sid, _ := r.Attributes["1061"].(float64)
			unlocked := rankFactNumber(r.Attributes["803402004"])
			if int64(sid) != server || unlocked <= 0 {
				continue
			}
			var q struct{ Period, Score int64 }
			if b := r.Data["rocket-qualification:v1"]; len(b) > 0 {
				if err = json.Unmarshal(b, &q); err != nil {
					return nil, err
				}
			}
			if q.Period == period && q.Score > 0 {
				out = append(out, r)
				scores[r.ID] = q.Score
			}
		}
		sort.Slice(out, func(i, j int) bool {
			if scores[out[i].ID] == scores[out[j].ID] {
				return out[i].ID < out[j].ID
			}
			return scores[out[i].ID] > scores[out[j].ID]
		})
		return out[:min(len(out), 30)], nil
	}
	indexed, err := s.rankingIndexExists("idx_rank_rocket_pioneers")
	if err != nil {
		return nil, err
	}
	query := "SELECT payload FROM roles WHERE rank_server=? AND rank_rocket_period=? AND rank_rocket_unlocked=1 AND rank_rocket_sort_score<0 AND role_id>0"
	order := "rank_rocket_sort_score,role_id"
	if !indexed {
		query = `SELECT payload FROM roles WHERE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."1061"')) AS SIGNED)=? AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."rocket-qualification:v1".Period')) AS SIGNED)=? AND (CASE JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."803402004"')) WHEN 'true' THEN 1 WHEN 'false' THEN 0 ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."803402004"')) AS SIGNED)>0 END)=1 AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."rocket-qualification:v1".Score')) AS SIGNED)>0 AND role_id>0`
		order = `-CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."rocket-qualification:v1".Score')) AS SIGNED),role_id`
	}
	query += ` AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>? ORDER BY ` + order + " LIMIT 30"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, query, server, period, "\x00")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Role{}
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		var r Role
		if err = json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}
