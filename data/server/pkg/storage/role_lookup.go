package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// RolesByID uses the existing MySQL role_id index. Public profile reads must not
// load every role and every shared ledger merely to display one chat avatar.
func (s *Store) RolesByID(ids []int64) (map[int64]*Role, error) {
	if len(ids) > 100 {
		return nil, fmt.Errorf("too many role IDs")
	}
	wanted := map[int64]bool{}
	args := []any{}
	for _, id := range ids {
		if id > 0 && !wanted[id] {
			wanted[id] = true
			args = append(args, id)
		}
	}
	result := map[int64]*Role{}
	if len(args) == 0 {
		return result, nil
	}
	add := func(r *Role) error {
		if !wanted[r.ID] || r.Account == "" || strings.HasPrefix(r.Account, "\x00") {
			return nil
		}
		if old := result[r.ID]; old != nil && old.Account != r.Account {
			return fmt.Errorf("ambiguous role ID")
		}
		result[r.ID] = r
		return nil
	}
	if s.db == nil {
		roles, err := s.RankingRoles()
		if err != nil {
			return nil, err
		}
		for _, r := range roles {
			if err = add(r); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	query := "SELECT payload FROM roles WHERE role_id IN (" + strings.TrimSuffix(strings.Repeat("?,", len(args)), ",") + ")"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		var r Role
		if err = json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		if err = add(&r); err != nil {
			return nil, err
		}
	}
	return result, rows.Err()
}
