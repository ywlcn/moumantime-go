package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ranking reads committed role snapshots, never cache-only mutations. System
// ledgers and authentication records are excluded. Call outside transactions.
func (s *Store) RankingRoles() ([]*Role, error) {
	roles := []*Role{}
	decode := func(b []byte) error {
		var r Role
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		if r.ID > 0 && r.Account != "" && !strings.HasPrefix(r.Account, "\x00") {
			roles = append(roles, &r)
		}
		return nil
	}
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rows, err := s.db.QueryContext(ctx, "SELECT payload FROM roles")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var b []byte
			if err = rows.Scan(&b); err != nil {
				return nil, err
			}
			if err = decode(b); err != nil {
				return nil, err
			}
		}
		return roles, rows.Err()
	}
	unlock, err := s.jsonExclusiveLock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	files, err := filepath.Glob(filepath.Join(s.dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if err = decode(b); err != nil {
			return nil, err
		}
	}
	return roles, nil
}
