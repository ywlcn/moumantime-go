package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"time"
)

// LoadPrivateData reads one committed private value without creating a role,
// refreshing a cache, or rewriting the role. The result deliberately omits all
// attributes, state, and unrelated private values.
func (s *Store) LoadPrivateData(account, key string) (*Role, error) {
	if s.closed.Load() {
		return nil, errors.New("storage closed")
	}
	if s.db != nil {
		quoted, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var id int64
		var owner sql.NullString
		var value []byte
		err = s.db.QueryRowContext(ctx, "SELECT role_id, JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')), JSON_EXTRACT(payload, ?) FROM roles WHERE account_key=?", "$.data."+string(quoted), accountKey(account)).Scan(&id, &owner, &value)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if !owner.Valid || owner.String != account {
			return nil, errors.New("account ownership mismatch")
		}
		r := &Role{ID: id, Account: owner.String}
		if value != nil {
			r.Data = map[string]json.RawMessage{key: append(json.RawMessage(nil), value...)}
		}
		return r, nil
	}
	unlock, err := s.jsonAccountLock(account)
	if err != nil {
		return nil, err
	}
	defer unlock()
	data, err := os.ReadFile(s.file(account))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Decode only identity and raw private values; large attribute objects do not
	// need to be materialized for mailbox polling.
	var saved struct {
		ID      int64                      `json:"id"`
		Account string                     `json:"account"`
		Data    map[string]json.RawMessage `json:"data"`
	}
	if err = json.Unmarshal(data, &saved); err != nil {
		return nil, err
	}
	if saved.Account != account {
		return nil, errors.New("account ownership mismatch")
	}
	r := &Role{ID: saved.ID, Account: saved.Account}
	if value, exists := saved.Data[key]; exists {
		r.Data = map[string]json.RawMessage{key: value}
	}
	return r, nil
}
