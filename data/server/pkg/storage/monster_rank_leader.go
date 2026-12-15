package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// MonsterRankLeader selects a real day-specific champion. Retained previous
// damage never overrides a current record for the same target day.
func (s *Store) MonsterRankLeader(day int64) (*Role, error) {
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		var winner *Role
		var best int64
		for _, r := range roles {
			score := int64(0)
			if roleNumber(r, "2077") == day {
				score = roleNumber(r, "3077")
			} else if r.State["monster:previous-day"] == day {
				score = r.State["monster:previous-damage"]
			}
			if score > 0 && (winner == nil || score > best || score == best && r.ID < winner.ID) {
				winner = r
				best = score
			}
		}
		return winner, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	query := `SELECT role_id,role_account,score FROM (
 (SELECT role_id,JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')) role_account,rank_monster_damage score FROM roles FORCE INDEX(idx_rank_monster) WHERE rank_monster_day=? AND rank_monster_damage>0 AND role_id>0 AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>? ORDER BY rank_monster_damage DESC,role_id LIMIT 1)
 UNION ALL
 (SELECT role_id,JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')) role_account,rank_monster_previous_damage score FROM roles FORCE INDEX(idx_rank_monster_previous) WHERE rank_monster_previous_day=? AND (rank_monster_day IS NULL OR rank_monster_day<>?) AND rank_monster_previous_damage>0 AND role_id>0 AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>? ORDER BY rank_monster_previous_damage DESC,role_id LIMIT 1)
 ) leaders ORDER BY score DESC,role_id LIMIT 1`
	r := &Role{Attributes: map[string]any{}}
	var score int64
	err := s.db.QueryRowContext(ctx, query, day, "\x00", day, day, "\x00").Scan(&r.ID, &r.Account, &score)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// A partial role represents the chosen effective day, not a writable snapshot.
	r.Set(2077, day)
	r.Set(3077, score)
	return r, nil
}
