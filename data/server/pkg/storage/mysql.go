package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

// Credentials are loaded from a protected file, never command-line arguments.
type Config struct {
	MySQLUser         string `json:"mysql_user"`
	MySQLPassword     string `json:"mysql_password"`
	MySQLAddress      string `json:"mysql_address"`
	MySQLDatabase     string `json:"mysql_database"`
	RedisAddress      string `json:"redis_address"`
	RedisPassword     string `json:"redis_password"`
	MySQLMaxOpenConns int    `json:"mysql_max_open_conns,omitempty"`
	MySQLMaxIdleConns int    `json:"mysql_max_idle_conns,omitempty"`
	// Optional deployment/restore epoch; database identity is always included.
	CacheNamespace string `json:"cache_namespace,omitempty"`
}

func OpenConfig(file string) (*Store, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var c Config
	if err = json.Unmarshal(b, &c); err != nil {
		return nil, errors.New("invalid storage config")
	}
	maxOpen, maxIdle, err := c.mysqlPoolLimits()
	if err != nil {
		return nil, err
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = c.MySQLUser, c.MySQLPassword, "tcp", c.MySQLAddress, c.MySQLDatabase
	cfg.ParseTime = true
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, errors.New("invalid MySQL configuration")
	}
	configureMySQLPool(db, maxOpen, maxIdle)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("MySQL connection failed")
	}
	if c.RedisAddress == "" {
		db.Close()
		return nil, errors.New("Redis address required")
	}
	cache := redis.NewClient(&redis.Options{Addr: c.RedisAddress, Password: c.RedisPassword, DialTimeout: cacheBudget, ReadTimeout: cacheBudget, WriteTimeout: cacheBudget, PoolTimeout: cacheBudget, MaxRetries: -1, ContextTimeoutEnabled: true})
	return &Store{db: db, cache: cache, cacheNamespace: databaseCacheNamespace(c)}, nil
}

func (s *Store) Close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.cache != nil {
			s.cache.Close()
		}
		if s.db != nil {
			s.db.Close()
		}
		if s.json != nil {
			// Drain active JSON operations before releasing the directory lease.
			// Queued/new operations observe closed after acquiring their gate.
			s.json.gate.Lock()
			s.json.auth.Lock()
			releaseJSONDirectory(s.dir)
			s.json.auth.Unlock()
			s.json.gate.Unlock()
		}
	})
}
func accountKey(account string) string {
	h := sha256.Sum256([]byte(account))
	return hex.EncodeToString(h[:])
}

const cacheBudget = 250 * time.Millisecond

func databaseCacheNamespace(c Config) string {
	// Length-delimited JSON avoids ambiguous separators. Credentials never enter keys.
	b, _ := json.Marshal([]string{c.MySQLAddress, c.MySQLDatabase, c.CacheNamespace})
	return accountKey(string(b))
}
func (s *Store) cacheKey(account string) string {
	return fmt.Sprintf("shiguang:%s:role:%s:current", s.cacheNamespace, accountKey(account))
}
func (s *Store) authCacheKey(tokenHash string) string {
	return "shiguang:" + s.cacheNamespace + ":auth:" + tokenHash
}
func (s *Store) cacheRole(account string, version int64, b []byte) {
	s.cacheRoles(map[string]int64{account: version}, map[string][]byte{account: b})
}
func (s *Store) cacheRoles(versions map[string]int64, payloads map[string][]byte) {
	if s.cache == nil || len(payloads) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cacheBudget)
	defer cancel()
	// One bounded pipeline after the SQL commit, never one timeout per participant.
	// Each account has one bounded entry. The script rejects late and equal writes.
	_, _ = s.cache.Pipelined(ctx, func(p redis.Pipeliner) error {
		for account, b := range payloads {
			if version := versions[account]; version > 0 {
				p.Eval(ctx, roleCacheUpdateScript, []string{s.cacheKey(account)}, encodeRoleCache(version, b), int64((5*time.Minute)/time.Millisecond))
			}
		}
		return nil
	})
}

func (s *Store) sqlTransaction(account string, init func() *Role, change func(*Role) error) (*Role, error) {
	return s.sqlTransactionMode(account, init, change, false)
}

func (s *Store) sqlTransactionMode(account string, init func() *Role, change func(*Role) error, skipUnchanged bool) (*Role, error) {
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
	initial := init()
	if initial == nil || initial.Account != account {
		return nil, errors.New("invalid initial role")
	}
	b, err := json.Marshal(initial)
	if err != nil {
		return nil, err
	}
	key := accountKey(account)
	// The upsert obtains a row lock even for simultaneous first logins.
	inserted, err := tx.ExecContext(ctx, "INSERT INTO roles(account_key,role_id,payload,version) VALUES(?,?,?,1) ON DUPLICATE KEY UPDATE account_key=account_key", key, initial.ID, b)
	if err != nil {
		return nil, err
	}
	var version int64
	if err = tx.QueryRowContext(ctx, "SELECT version FROM roles WHERE account_key=? FOR UPDATE", key).Scan(&version); err != nil {
		return nil, err
	}
	// The login burst repeats this for every activity. The row lock above is
	// enough to notice another save; the payload itself is already in memory.
	fromLive := false
	if cached, ok := s.livePayload(account, version); ok {
		b = cached
		fromLive = true
	} else if err = tx.QueryRowContext(ctx, "SELECT payload FROM roles WHERE account_key=?", key).Scan(&b); err != nil {
		return nil, err
	}
	var role *Role
	if fromLive {
		if decoded, ok := s.cloneLiveRole(account, version); ok {
			role = decoded
		}
	}
	if role == nil {
		role = &Role{}
		if err = json.Unmarshal(b, role); err != nil {
			return nil, err
		}
	}
	if role.Account != account {
		return nil, errors.New("account ownership mismatch")
	}
	stored := append([]byte(nil), b...)
	s.restoreLive(account, version, stored, role)
	var beforeFacts map[string]rankFact
	if mode.ready {
		n, _ := inserted.RowsAffected()
		if n == 0 {
			beforeFacts, err = extractRankingFacts(role, mode.config)
			if err != nil {
				return nil, err
			}
		}
	}
	var before *Role
	if skipUnchanged {
		before = clonePersistView(role)
	}
	if err = change(role); err != nil {
		return nil, err
	}
	if before != nil && persistEqual(before, role) {
		// Commit also retains a newly initialized row. Existing rows keep their
		// version and cache entry; no uncommitted data is published.
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		s.rememberLive(account, version, stored, role)
		return role, nil
	}
	if mode.ready {
		after, er := extractRankingFacts(role, mode.config)
		if er != nil {
			return nil, er
		}
		if er = applyRankingFacts(ctx, tx, key, beforeFacts, after); er != nil {
			return nil, er
		}
	}
	b, err = json.Marshal(role)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE roles SET payload=?,version=version+1 WHERE account_key=?", b, key); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	s.cacheRole(account, version+1, b)
	s.rememberLive(account, version+1, b, role)
	return role, nil
}

// MySQL's version validates the cache entry; cache loss or stale entries cannot roll back a role.
func (s *Store) LoadOrCreate(account string, init func() *Role) (*Role, error) {
	if s.db == nil {
		return s.Transaction(account, init, func(*Role) error { return nil })
	}
	// This process is the only writer. A published snapshot is the committed row,
	// so repeated world reads do not recheck MySQL or parse the payload again.
	if role, ok := s.cloneLiveRole(account, 0); ok {
		return role, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var version int64
	err := s.db.QueryRowContext(ctx, "SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return s.sqlTransaction(account, init, func(*Role) error { return nil })
	}
	if err != nil {
		return nil, err
	}
	cacheCtx, cacheCancel := context.WithTimeout(ctx, cacheBudget)
	b, cacheErr := s.cache.Get(cacheCtx, s.cacheKey(account)).Bytes()
	cacheCancel()
	if cacheErr == nil {
		b, cacheErr = decodeRoleCache(b, version)
	}
	if cacheErr == nil {
		var r Role
		if json.Unmarshal(b, &r) == nil && r.Account == account {
			return &r, nil
		}
	}
	if err = s.db.QueryRowContext(ctx, "SELECT payload,version FROM roles WHERE account_key=?", accountKey(account)).Scan(&b, &version); err != nil {
		return nil, err
	}
	var r Role
	if err = json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if r.Account != account {
		return nil, errors.New("account ownership mismatch")
	}
	s.cacheRole(account, version, b)
	s.rememberCold(account, version, b, &r)
	return &r, nil
}

// ImportJSON preserves existing SQL rows and never removes the original files.
func (s *Store) ImportJSON(dir string) (int, error) {
	if s.db == nil {
		return 0, errors.New("import requires MySQL")
	}
	mode, err := s.rankingFactsMode()
	if err != nil {
		return 0, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return count, err
		}
		var r Role
		if err = json.Unmarshal(b, &r); err != nil {
			return count, err
		}
		if r.Account == "" || r.ID <= 0 || r.Attributes == nil {
			return count, errors.New("invalid legacy role")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		n, err := s.importRoleWithFacts(ctx, &r, b, mode)
		cancel()
		if err != nil {
			return count, err
		}
		count += int(n)
	}
	return count, nil
}
