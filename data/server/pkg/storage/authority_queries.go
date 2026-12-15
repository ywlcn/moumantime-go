package storage

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func roleNumber(r *Role, key string) int64 {
	v, _ := strconv.ParseFloat(fmt.Sprint(r.Attributes[key]), 64)
	return int64(v)
}

// MonsterRankAhead counts only yesterday's positive scores ahead of the actor.
// Current-day fields take precedence over the retained previous-day fields.
func (s *Store) MonsterRankAhead(day, score, actorID int64) (int64, error) {
	if score <= 0 {
		return 0, fmt.Errorf("invalid monster rank score")
	}
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return 0, err
		}
		var count int64
		for _, r := range roles {
			v := int64(0)
			if roleNumber(r, "2077") == day {
				v = roleNumber(r, "3077")
			} else if r.State["monster:previous-day"] == day {
				v = r.State["monster:previous-damage"]
			}
			if r.ID != actorID && (v > score || v == score && r.ID < actorID) {
				count++
			}
		}
		return count, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// UNION ALL keeps each day/damage branch indexable, without double-counting
	// roles whose current and retained day both equal the target day.
	query := `SELECT SUM(n) FROM (
 SELECT COUNT(*) n FROM roles FORCE INDEX (idx_rank_monster) WHERE rank_monster_day=? AND (rank_monster_damage>? OR (rank_monster_damage=? AND role_id<?)) AND role_id>0 AND role_id<>? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>?
 UNION ALL
 SELECT COUNT(*) n FROM roles FORCE INDEX (idx_rank_monster_previous) WHERE rank_monster_previous_day=? AND (rank_monster_day IS NULL OR rank_monster_day<>?) AND (rank_monster_previous_damage>? OR (rank_monster_previous_damage=? AND role_id<?)) AND role_id>0 AND role_id<>? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>?
 ) ranks`
	var count int64
	err := s.db.QueryRowContext(ctx, query, day, score, score, actorID, actorID, "\x00", day, day, score, score, actorID, actorID, "\x00").Scan(&count)
	return count, err
}

// RoleNameConflict returns only exact same-server names, never a display cache.
// Missing SQL indexes fail explicitly; deploy the offline ranking migration.
func (s *Store) RoleNameConflict(server int64, name string, excludeID int64) ([]*Role, error) {
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		for _, r := range roles {
			if r.ID != excludeID && roleNumber(r, "1061") == server && r.Attributes["7001"] == name {
				return []*Role{r}, nil
			}
		}
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	serverFilter := "rank_server=?"
	if server == 0 {
		serverFilter = "(rank_server=? OR rank_server IS NULL)"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT role_id,rank_role_name FROM roles FORCE INDEX (idx_rank_role_name) WHERE `+serverFilter+` AND rank_role_name=? AND BINARY rank_role_name=BINARY ? AND role_id>0 AND role_id<>? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>? LIMIT 1`, server, name, name, excludeID, "\x00")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var actual string
		if err = rows.Scan(&id, &actual); err != nil {
			return nil, err
		}
		// Binary collation may still pad trailing spaces; Go comparison preserves
		// the existing exact Unicode string equality.
		if strings.Compare(actual, name) == 0 {
			return []*Role{{ID: id, Attributes: map[string]any{"1061": server, "7001": actual}}}, nil
		}
	}
	return nil, rows.Err()
}
