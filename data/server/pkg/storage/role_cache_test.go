package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRoleCacheEnvelope(t *testing.T) {
	for _, v := range []int64{1, 9007199254740992, 9007199254740993, math.MaxInt64} {
		value := encodeRoleCache(v, []byte("payload"))
		got, err := decodeRoleCache(value, v)
		if err != nil || string(got) != "payload" {
			t.Fatal(v, err)
		}
		if _, err := decodeRoleCache(value, v-1); err == nil {
			t.Fatal("accepted wrong version")
		}
	}
}

// Explicitly gated: this holds a fixed population for a minute, not a growing
// stream of synthetic accounts. It touches only a unique Redis namespace.
func TestRoleCacheStableHistory(t *testing.T) {
	if os.Getenv("SHIGUANG_CACHE_STABILITY") != "1" {
		t.Skip("60-second Redis stability test not enabled")
	}
	raw, err := os.ReadFile(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if json.Unmarshal(raw, &cfg) != nil || cfg.RedisAddress != "127.0.0.1:33308" || cfg.MySQLAddress != "127.0.0.1:33307" || cfg.MySQLDatabase != "multiplayer_verify" {
		t.Fatal("refusing non-isolated target")
	}
	s, err := OpenConfig(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.cacheNamespace += fmt.Sprintf("-stable-%d", time.Now().UnixNano())
	ctx := context.Background()
	values, versions := map[string][]byte{}, map[string]int64{}
	for i := 0; i < 500; i++ {
		values[fmt.Sprint(i)] = []byte(strings.Repeat("s", 4096))
	}
	start := time.Now()
	for round := 0; round <= 60; round++ {
		if round > 0 {
			time.Sleep(time.Until(start.Add(time.Duration(round) * time.Second)))
		}
		for account := range values {
			versions[account] = int64(round + 1)
		}
		s.cacheRoles(versions, values)
		if round%10 != 0 {
			continue
		}
		keys := 0
		var ownBytes int64
		it := s.cache.Scan(ctx, 0, "shiguang:"+s.cacheNamespace+":role:*", 1000).Iterator()
		for it.Next(ctx) {
			keys++
			n, err := s.cache.MemoryUsage(ctx, it.Val()).Result()
			if err != nil {
				t.Fatal(err)
			}
			ownBytes += n
		}
		if it.Err() != nil {
			t.Fatal(it.Err())
		}
		if keys != 500 {
			t.Fatalf("round=%d keys=%d", round, keys)
		}
		info, err := s.cache.Info(ctx, "memory").Result()
		if err != nil {
			t.Fatal(err)
		}
		var memory []string
		for _, line := range strings.Split(info, "\n") {
			if strings.HasPrefix(line, "used_memory:") || strings.HasPrefix(line, "used_memory_rss:") {
				memory = append(memory, strings.TrimSpace(line))
			}
		}
		t.Logf("elapsed=%s rounds=%d fixed_accounts=500 keys=%d namespace_bytes=%d global_%s", time.Since(start).Round(time.Millisecond), round+1, keys, ownBytes, strings.Join(memory, " "))
	}
	for account := range values {
		b, err := s.cache.Get(ctx, s.cacheKey(account)).Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = decodeRoleCache(b, 61); err != nil {
			t.Fatal("latest round missing", err)
		}
	}
}

func TestSingleRoleCacheIntegration(t *testing.T) {
	path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if path == "" {
		t.Skip("isolated SQL/Redis not enabled")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if json.Unmarshal(raw, &cfg) != nil || cfg.MySQLAddress != "127.0.0.1:33307" || cfg.MySQLDatabase != "multiplayer_verify" || cfg.RedisAddress != "127.0.0.1:33308" {
		t.Fatal("refusing non-isolated target")
	}
	s, err := OpenConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.cacheNamespace += fmt.Sprintf("-single-%d", time.Now().UnixNano())
	ctx := context.Background()
	account := "exact-int64"
	read := func(v int64, want string) {
		t.Helper()
		raw, err := s.cache.Get(ctx, s.cacheKey(account)).Bytes()
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeRoleCache(raw, v)
		if err != nil || string(got) != want {
			t.Fatalf("version=%d payload=%q err=%v", v, got, err)
		}
	}
	const big int64 = 9007199254740992
	s.cacheRole(account, big, []byte("first"))
	s.cacheRole(account, big+1, []byte("second"))
	s.cacheRole(account, big, []byte("stale"))
	s.cacheRole(account, big+1, []byte("conflicting"))
	read(big+1, "second")
	before := s.cache.PTTL(ctx, s.cacheKey(account)).Val()
	time.Sleep(15 * time.Millisecond)
	s.cacheRole(account, big+1, []byte("second"))
	if after := s.cache.PTTL(ctx, s.cacheKey(account)).Val(); after >= before {
		t.Fatal("same version refreshed TTL")
	}
	var wg sync.WaitGroup
	for i := int64(1); i <= 100; i++ {
		wg.Add(1)
		go func(v int64) { defer wg.Done(); s.cacheRole(account, big+v, []byte(fmt.Sprint(v))) }(i)
	}
	wg.Wait()
	read(big+100, "100")
	s.cacheRole(account, math.MaxInt64, []byte("max"))
	s.cacheRole(account, math.MaxInt64-1, []byte("stale-max"))
	read(math.MaxInt64, "max")

	// Equal-sized history demonstrates bounded key count without deleting or
	// flushing any key. Both namespaces expire naturally after five minutes.
	const actors, revisions = 500, 10
	payload := []byte(strings.Repeat("x", 4096))
	legacyPrefix := "shiguang:" + s.cacheNamespace + ":legacy:"
	for v := int64(1); v <= revisions; v++ {
		versions, values := map[string]int64{}, map[string][]byte{}
		pipe := s.cache.Pipeline()
		for i := 0; i < actors; i++ {
			a := fmt.Sprintf("load-%d", i)
			versions[a], values[a] = v, payload
			pipe.Set(ctx, fmt.Sprintf("%s%s:v%d", legacyPrefix, a, v), payload, 5*time.Minute)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			t.Fatal(err)
		}
		s.cacheRoles(versions, values)
	}
	measure := func(pattern string) (int, int64) {
		var count int
		var bytes int64
		iter := s.cache.Scan(ctx, 0, pattern, 1000).Iterator()
		for iter.Next(ctx) {
			count++
			n, err := s.cache.MemoryUsage(ctx, iter.Val()).Result()
			if err != nil {
				t.Fatal(err)
			}
			bytes += n
		}
		if err := iter.Err(); err != nil {
			t.Fatal(err)
		}
		return count, bytes
	}
	oldN, oldBytes := measure(legacyPrefix + "*")
	newN, newBytes := measure("shiguang:" + s.cacheNamespace + ":role:*")
	if oldN != actors*revisions || newN != actors+1 {
		t.Fatalf("keys old=%d new=%d", oldN, newN)
	}
	t.Logf("500 actors x 10 revisions, 4KiB payload: legacy keys=%d memory=%d; single keys=%d memory=%d", oldN, oldBytes, newN, newBytes)
	// Real SQL must win even when a cache contains a different/higher version.
	init := func() *Role {
		return &Role{Account: s.cacheNamespace + "-sql-authority", ID: time.Now().UnixNano(), State: map[string]int64{"value": 1}}
	}
	r, err := s.LoadOrCreate(s.cacheNamespace+"-sql-authority", init)
	if err != nil {
		t.Fatal(err)
	}
	r.State["value"] = 999
	b, _ := json.Marshal(r)
	s.cacheRole(r.Account, math.MaxInt64, b)
	r, err = s.LoadOrCreate(r.Account, init)
	if err != nil || r.State["value"] != 1 {
		t.Fatal("SQL version authority lost", err)
	}

}
