package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// RankingFactParticipants returns only eligible current-period facts of the
// requested kinds. Its partial roles are read-only inputs, never writable saves.
func (s *Store) RankingFactParticipants(server, period int64, kinds []string) ([]*Role, error) {
	wanted := map[string]bool{}
	for _, k := range kinds {
		if k != "" {
			wanted[k] = true
		}
	}
	if len(wanted) == 0 {
		return []*Role{}, nil
	}
	if len(wanted) > 64 {
		return nil, fmt.Errorf("too many ranking fact kinds")
	}
	merged := map[string]*Role{}
	merge := func(r *Role) error {
		old := merged[r.Account]
		if old == nil {
			merged[r.Account] = r
			return nil
		}
		if old.ID != r.ID {
			return fmt.Errorf("inconsistent ranking account identity")
		}
		if old.Data == nil {
			old.Data = map[string]json.RawMessage{}
		}
		for k, v := range r.Attributes {
			old.Attributes[k] = v
		}
		for k, v := range r.Data {
			old.Data[k] = v
		}
		return nil
	}
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			if rankFactNumber(role.Attributes["1061"]) != server {
				continue
			}
			facts, err := extractRankingFacts(role, nil)
			if err != nil {
				return nil, err
			}
			for kind, fact := range facts {
				if wanted[kind] && fact.Period == period && fact.Eligible {
					var r Role
					if err = json.Unmarshal([]byte(fact.Payload), &r); err != nil {
						return nil, err
					}
					if err = merge(&r); err != nil {
						return nil, err
					}
				}
			}
		}
	} else {
		if err := s.requireRankingFacts(); err != nil {
			return nil, err
		}
		args := []any{}
		for k := range wanted {
			args = append(args, k)
		}
		args = append(args, server, period)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		rows, err := s.db.QueryContext(ctx, "SELECT payload FROM role_rank_facts WHERE kind IN ("+strings.TrimSuffix(strings.Repeat("?,", len(wanted)), ",")+") AND server_id=? AND period=? AND eligible=1", args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			if err = rows.Scan(&b); err != nil {
				return nil, err
			}
			var r Role
			if err = json.Unmarshal(b, &r); err != nil {
				return nil, err
			}
			if err = merge(&r); err != nil {
				return nil, err
			}
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]*Role, 0, len(merged))
	for _, r := range merged {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) NumericRankLeader(spec RankFactDefinition, period int64) ([]*Role, error) {
	kind := fmt.Sprintf("rank:%d", spec.ID)
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		var best *rankFact
		for _, r := range roles {
			if !PublicPlayerRole(r) {
				continue
			}
			facts, err := extractRankingFacts(r, &RankingFactConfig{Ranks: []RankFactDefinition{spec}})
			if err != nil {
				return nil, err
			}
			fact, ok := facts[kind]
			if !ok || !fact.Eligible || fact.Period != period {
				continue
			}
			if best == nil || fact.SortScore < best.SortScore || fact.SortScore == best.SortScore && fact.RoleID < best.RoleID {
				copy := fact
				best = &copy
			}
		}
		if best == nil {
			return []*Role{}, nil
		}
		var role Role
		if err = json.Unmarshal([]byte(best.Payload), &role); err != nil {
			return nil, err
		}
		return []*Role{&role}, nil
	}
	if err := s.requireRankingFacts(); err != nil {
		return nil, err
	}
	mode, err := s.rankingFactsMode()
	if err != nil {
		return nil, err
	}
	found := false
	for _, stored := range mode.config.Ranks {
		if stored == spec {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("ranking fact configuration changed; explicit backfill required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, "SELECT payload FROM role_rank_facts WHERE kind=? AND period=? AND eligible=1 AND role_id BETWEEN ? AND ? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')) LIKE 'acc:%' ORDER BY sort_score,role_id LIMIT 1", kind, period, publicRoleIDMin, publicRoleIDMax)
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
