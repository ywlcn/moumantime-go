package storage

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// TransactionMany commits participants together. JSON uses a durable roll-forward
// journal; every reader recovers it before exposing any role. SQL locks accounts
// in sorted order and commits one database transaction.
func (s *Store) TransactionMany(initializers map[string]func() *Role, change func(map[string]*Role) error) (map[string]*Role, error) {
	if len(initializers) == 0 || len(initializers) > 128 {
		return nil, errors.New("invalid participant count")
	}
	accounts := make([]string, 0, len(initializers))
	for account, init := range initializers {
		if account == "" || init == nil {
			return nil, errors.New("invalid participant")
		}
		accounts = append(accounts, account)
	}
	sort.Strings(accounts)
	if s.db != nil {
		return s.sqlTransactionMany(accounts, initializers, change)
	}
	releaseAccounts := s.json.lockAccounts(accounts)
	defer releaseAccounts()
	unlock, err := s.jsonExclusiveLock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	roles := map[string]*Role{}
	for _, account := range accounts {
		b, err := os.ReadFile(s.file(account))
		r := new(Role)
		if os.IsNotExist(err) {
			r = initializers[account]()
		} else if err != nil {
			return nil, err
		} else if err = json.Unmarshal(b, r); err != nil {
			return nil, err
		}
		if r == nil || r.Account != account {
			return nil, errors.New("participant ownership mismatch")
		}
		roles[account] = r
	}
	if err := change(roles); err != nil {
		return nil, err
	}
	for account, r := range roles {
		if r == nil || r.Account != account || initializers[account] == nil {
			return nil, errors.New("participant ownership changed")
		}
	}
	if len(roles) != len(accounts) {
		return nil, errors.New("participant set changed")
	}
	b, err := json.Marshal(roles)
	if err != nil {
		return nil, err
	}
	// Journal publication is the commit point. A crash after this point is
	// recovered before any subsequent file read, including on process restart.
	s.json.pending = true
	if err = s.replaceDurable(filepath.Join(s.dir, "multi-commit.json"), b); err != nil {
		return nil, err
	}
	if err = s.recoverMulti(); err != nil {
		return nil, err
	}
	s.json.pending = false
	return roles, nil
}

func (s *Store) replaceDurable(path string, b []byte) error {
	f, err := os.CreateTemp(s.dir, "commit-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return renameCommittedFile(f.Name(), path)
}

// Caller owns the directory coordinator's exclusive gate.
func (s *Store) recoverMulti() error {
	path := filepath.Join(s.dir, "multi-commit.json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var roles map[string]*Role
	if err = json.Unmarshal(b, &roles); err != nil {
		return err
	}
	if len(roles) == 0 || len(roles) > 128 {
		return errors.New("invalid multi-role journal")
	}
	for account, r := range roles {
		if r == nil || account == "" || r.Account != account {
			return errors.New("invalid journal ownership")
		}
	}
	for account, r := range roles {
		b, err = json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		if err = s.replaceDurable(s.file(account), b); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func (s *Store) sqlTransactionMany(accounts []string, initializers map[string]func() *Role, change func(map[string]*Role) error) (map[string]*Role, error) {
	mode, err := s.rankingFactsMode()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	roles := map[string]*Role{}
	versions := map[string]int64{}
	stored := map[string][]byte{}
	beforeView := map[string]*Role{}
	beforeFacts := map[string]map[string]rankFact{}
	for _, account := range accounts {
		r := initializers[account]()
		if r == nil || r.Account != account {
			return nil, errors.New("invalid initial participant")
		}
		b, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		key := accountKey(account)
		inserted, err := tx.ExecContext(ctx, "INSERT INTO roles(account_key,role_id,payload,version) VALUES(?,?,?,1) ON DUPLICATE KEY UPDATE account_key=account_key", key, r.ID, b)
		if err != nil {
			return nil, err
		}
		var version int64
		// MySQL JSON rewrites the payload, so the stored bytes do not match the
		// Go document. Reuse the in-memory copy when the version is unchanged;
		// otherwise the combat cache can never survive a multi-role transaction.
		if err = tx.QueryRowContext(ctx, "SELECT version FROM roles WHERE account_key=? FOR UPDATE", key).Scan(&version); err != nil {
			return nil, err
		}
		if cached, ok := s.livePayload(account, version); ok {
			b = append([]byte(nil), cached...)
		} else if err = tx.QueryRowContext(ctx, "SELECT payload FROM roles WHERE account_key=?", key).Scan(&b); err != nil {
			return nil, err
		}
		r = new(Role)
		if err = json.Unmarshal(b, r); err != nil {
			return nil, err
		}
		if r.Account != account {
			return nil, errors.New("participant ownership mismatch")
		}
		s.restoreLive(account, version, b, r)
		if mode.ready {
			n, _ := inserted.RowsAffected()
			if n == 0 {
				beforeFacts[account], err = extractRankingFacts(r, mode.config)
				if err != nil {
					return nil, err
				}
			}
		}
		roles[account] = r
		versions[account] = version
		stored[account] = append([]byte(nil), b...)
		beforeView[account] = clonePersistView(r)
	}
	if err = change(roles); err != nil {
		return nil, err
	}
	if len(roles) != len(accounts) {
		return nil, errors.New("participant set changed")
	}
	payloads := map[string][]byte{}
	changedVersions := map[string]int64{}
	for _, account := range accounts {
		r := roles[account]
		if r == nil || r.Account != account {
			return nil, errors.New("participant ownership changed")
		}
		if persistEqual(beforeView[account], r) {
			payloads[account] = stored[account]
			continue
		}
		b, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		if mode.ready {
			after, er := extractRankingFacts(r, mode.config)
			if er != nil {
				return nil, er
			}
			if er = applyRankingFacts(ctx, tx, accountKey(account), beforeFacts[account], after); er != nil {
				return nil, er
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE roles SET payload=?,version=version+1 WHERE account_key=?", b, accountKey(account)); err != nil {
			return nil, err
		}
		versions[account]++
		payloads[account] = b
		changedVersions[account] = versions[account]
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	for _, account := range accounts {
		s.rememberLive(account, versions[account], payloads[account], roles[account])
	}
	s.cacheRoles(changedVersions, payloads)
	return roles, nil
}
