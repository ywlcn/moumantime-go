package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"
)

func TestCacheNamespaceIdentity(t *testing.T) {
	base := Config{MySQLAddress: "127.0.0.1:33307", MySQLDatabase: "multiplayer_verify"}
	first := databaseCacheNamespace(base)
	for _, change := range []func(*Config){func(c *Config) { c.MySQLAddress = "127.0.0.1:33309" }, func(c *Config) { c.MySQLDatabase = "other" }, func(c *Config) { c.CacheNamespace = "restore-2" }} {
		c := base
		change(&c)
		if first == databaseCacheNamespace(c) {
			t.Fatal("database/deployment cache collision")
		}
	}
	base.MySQLPassword = "not-a-real-secret"
	base.RedisPassword = "not-a-real-secret"
	base.MySQLUser = "different-login"
	if first != databaseCacheNamespace(base) {
		t.Fatal("credentials unexpectedly affect database identity")
	}
}

func slowCacheAddress(tb testing.TB) string {
	tb.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	var wg sync.WaitGroup
	acceptedDone := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(acceptedDone)
		for {
			c, er := listener.Accept()
			if er != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			wg.Add(1)
			go func() { defer wg.Done(); _, _ = io.Copy(io.Discard, c) }()
		}
	}()
	tb.Cleanup(func() {
		listener.Close()
		<-acceptedDone
		mu.Lock()
		for _, c := range conns {
			c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	return listener.Addr().String()
}

func TestCacheBatchSlowDeadline(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: slowCacheAddress(t), DialTimeout: cacheBudget, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer client.Close()
	s := &Store{cache: client, cacheNamespace: "unit-deadline"}
	for _, n := range []int{1, 8, 81} {
		versions, payloads := map[string]int64{}, map[string][]byte{}
		for i := 0; i < n; i++ {
			a := fmt.Sprint(i)
			versions[a] = 2
			payloads[a] = []byte(`{}`)
		}
		start := time.Now()
		s.cacheRoles(versions, payloads)
		elapsed := time.Since(start)
		if elapsed > time.Second {
			t.Fatalf("%d participants exceeded shared deadline: %s", n, elapsed)
		}
		t.Logf("blackhole Redis, %d participants: %s", n, elapsed)
	}
}

// Opt-in reproduction of the previous sequential post-commit cache loop. It
// contacts only a test TCP blackhole; it never writes SQL or production Redis.
func TestCacheLegacySlowComparison(t *testing.T) {
	if os.Getenv("SHIGUANG_CACHE_LEGACY_COMPARE") != "1" {
		t.Skip("slow legacy comparison not enabled")
	}
	client := redis.NewClient(&redis.Options{Addr: slowCacheAddress(t), DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, MaxRetries: -1})
	defer client.Close()
	start := time.Now()
	for i := 0; i < 8; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = client.Set(ctx, fmt.Sprintf("legacy-test-%d", i), "{}", time.Minute).Err()
		cancel()
	}
	t.Logf("previous per-role loop, 8 participants, blackhole: %s", time.Since(start))
	client2 := redis.NewClient(&redis.Options{Addr: slowCacheAddress(t), DialTimeout: cacheBudget, ReadTimeout: cacheBudget, WriteTimeout: cacheBudget, PoolTimeout: cacheBudget, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer client2.Close()
	s := &Store{cache: client2, cacheNamespace: "comparison"}
	versions, payloads := map[string]int64{}, map[string][]byte{}
	for i := 0; i < 8; i++ {
		key := fmt.Sprint(i)
		versions[key] = 2
		payloads[key] = []byte("{}")
	}
	start = time.Now()
	s.cacheRoles(versions, payloads)
	t.Logf("new shared-budget pipeline, 8 participants, blackhole: %s", time.Since(start))
}

// Real SQL/Redis tests require the explicitly approved isolated deployment.
func TestStage3CacheIntegration(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated SQL/Redis integration not enabled")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal("invalid isolated configuration")
	}
	if cfg.MySQLAddress != "127.0.0.1:33307" || cfg.MySQLDatabase != "multiplayer_verify" || cfg.RedisAddress != "127.0.0.1:33308" {
		t.Fatal("refusing non-isolated SQL/Redis target")
	}
	s, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stamp := time.Now().UnixNano()
	prefix := fmt.Sprintf("stage3-c-%d", stamp)
	initial := map[string]func() *Role{}
	for i := 0; i < 81; i++ {
		a := fmt.Sprintf("%s-%d", prefix, i)
		id := int64(900000000) + stamp%100000000 + int64(i)
		initial[a] = func() *Role {
			return &Role{ID: id, Account: a, Attributes: map[string]any{}, State: map[string]int64{"count": 0}}
		}
	}
	mutate := func(rows map[string]*Role) error {
		for _, r := range rows {
			r.State["count"]++
		}
		return nil
	}
	start := time.Now()
	rows, err := s.TransactionMany(initial, mutate)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("healthy Redis, 81-participant durable commit+cache: %s", time.Since(start))
	account := prefix + "-0"
	version := int64(0)
	if err = s.db.QueryRow("SELECT version FROM roles WHERE account_key=?", accountKey(account)).Scan(&version); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if n, er := s.cache.Exists(ctx, s.cacheKey(account)).Result(); er != nil || n != 1 {
		t.Fatal("batch cache population failed", er)
	}
	// Two namespace views share real Redis, account and version but differ in database identity.
	alternateCfg := cfg
	alternateCfg.MySQLDatabase = "stage3-c-other-database"
	alternate := &Store{db: s.db, cache: s.cache, cacheNamespace: databaseCacheNamespace(alternateCfg)}
	poison := *rows[account]
	poison.State = map[string]int64{"count": 999}
	b, _ := json.Marshal(&poison)
	alternate.cacheRole(account, version, b)
	loaded, err := s.LoadOrCreate(account, initial[account])
	if err != nil || loaded.State["count"] != 1 {
		t.Fatal("cross namespace role leakage", err)
	}
	if got, er := s.cache.Get(ctx, alternate.cacheKey(account)).Bytes(); er != nil || string(got) != string(encodeRoleCache(version, b)) {
		t.Fatal("alternate cache did not persist", er)
	}
	// Corrupt and absent entries fall back to SQL; stale versions cannot win.
	if er := s.cache.Set(ctx, s.cacheKey(account), "malformed", time.Minute).Err(); er != nil {
		t.Fatal(er)
	}
	loaded, err = s.LoadOrCreate(account, initial[account])
	if err != nil || loaded.State["count"] != 1 {
		t.Fatal("malformed cache fallback", err)
	}
	if _, err = s.Transaction(account, initial[account], func(r *Role) error { r.State["count"]++; return nil }); err != nil {
		t.Fatal(err)
	}
	s.cacheRole(account, version, b)
	loaded, err = s.LoadOrCreate(account, initial[account])
	if err != nil || loaded.State["count"] != 2 {
		t.Fatal("old version refill rollback", err)
	}
	refusal := errors.New("intentional rollback")
	if _, er := s.TransactionMany(initial, func(rs map[string]*Role) error { mutate(rs); return refusal }); !errors.Is(er, refusal) {
		t.Fatal("rollback failed", er)
	}
	// Blackhole only this client's Redis endpoint, never the isolated Redis process.
	slow := redis.NewClient(&redis.Options{Addr: slowCacheAddress(t), DialTimeout: cacheBudget, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, ContextTimeoutEnabled: true, MaxRetries: -1})
	defer slow.Close()
	blocked := &Store{db: s.db, cache: slow, cacheNamespace: s.cacheNamespace}
	start = time.Now()
	if _, err = blocked.TransactionMany(initial, mutate); err != nil {
		t.Fatal("cache outage rolled back committed SQL", err)
	}
	elapsed := time.Since(start)
	if elapsed > 3*time.Second {
		t.Fatalf("slow cache scaled with 81 participants: %s", elapsed)
	}
	t.Logf("blackhole Redis, 81-participant durable commit+cache: %s", elapsed)
	start = time.Now()
	loaded, err = blocked.LoadOrCreate(account, initial[account])
	if err != nil || loaded.State["count"] != 3 {
		t.Fatal("slow cache SQL fallback", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("slow cache fallback exceeded budget")
	}
	reopened, err := OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for a, init := range initial {
		r, er := reopened.LoadOrCreate(a, init)
		want := int64(2)
		if a == account {
			want = 3
		}
		if er != nil || r.State["count"] != want {
			t.Fatal("reopen lost committed/rollback state", er)
		}
	}
	// Auth keys share the database namespace, but revocation remains SQL-authoritative.
	username := prefix
	token := accountKey(prefix + "-token")
	if err = s.CreateAccount(Account{Username: username, PasswordHash: "test-only-hash", RoleAccount: account}); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateAuthSession(token, username, time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	fake, _ := json.Marshal(Account{Username: username, RoleAccount: "wrong-namespace-role"})
	if err = s.cache.Set(ctx, alternate.authCacheKey(accountKey(token)), fake, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	auth, err := s.AuthSession(token)
	if err != nil || auth.RoleAccount != account {
		t.Fatal("auth namespace leak", err)
	}
	cached, err := s.cache.Get(ctx, s.authCacheKey(accountKey(token))).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevokeAuthSession(token); err != nil {
		t.Fatal(err)
	}
	if err = s.cache.Set(ctx, s.authCacheKey(accountKey(token)), cached, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AuthSession(token); !errors.Is(err, ErrNoAccount) {
		t.Fatal("stale auth cache resurrected session", err)
	}
	t.Log("PASS real Redis namespace isolation, batch cache, malformed/late refill, rollback, slow-cache commit+fallback, new Store persistence, SQL auth revocation")
}
