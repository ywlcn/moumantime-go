package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// RolesByAccount reads existing authoritative records without initializing
// missing players. Both backends address only the requested keys.
func (s *Store) RolesByAccount(accounts []string) (map[string]*Role, error) {
	if len(accounts) > 100 {
		return nil, fmt.Errorf("too many role accounts")
	}
	wanted := map[string]bool{}
	args := []any{}
	for _, a := range accounts {
		if a != "" && !strings.HasPrefix(a, "\x00") && !wanted[a] {
			wanted[a] = true
			args = append(args, accountKey(a))
		}
	}
	out := map[string]*Role{}
	decode := func(b []byte) error {
		var r Role
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		if wanted[r.Account] && r.ID > 0 {
			out[r.Account] = &r
		}
		return nil
	}
	if len(args) == 0 {
		return out, nil
	}
	if s.db == nil {
		unlock, err := s.jsonExclusiveLock()
		if err != nil {
			return nil, err
		}
		defer unlock()
		for a := range wanted {
			b, err := os.ReadFile(s.file(a))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if err = decode(b); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, "SELECT payload FROM roles WHERE account_key IN ("+strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+")", args...)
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
	return out, rows.Err()
}
