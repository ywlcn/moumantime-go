package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnionDuelRewardsAuthoritativeLedgerAndConcurrentClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	begin := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC).Unix()
	now := begin + 60
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	base := fmt.Sprintf("stage2-a-union-duel-%d", time.Now().UnixNano())
	account, world := base, "\x00"+base
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	maker := func() *storage.Role {
		r := &storage.Role{ID: 882025862001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 8009), 1)
		return r
	}
	makers := map[string]func() *storage.Role{account: maker, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000862, Account: world, Attributes: map[string]any{}}
	}}
	tx := func(s *storage.Store, fn func(*storage.Role, *storage.Role) error) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error { return fn(rs[world], rs[account]) })
		return er
	}
	if er := tx(a, func(w, r *storage.Role) error { _, er := e.UnionDuelRewards(w, r, "enter", 862); return er }); !IsRefusal(er) {
		t.Fatal("missing authoritative config accepted", er)
	}
	// Explicit test-only schedule, scores, rewards and ranking. No such defaults
	// are installed into a running server or its activity configuration.
	ledger := UnionDuelLedger{Begin: begin, End: begin + 172800, ShowEnd: begin + 259200, LockAt: begin - 900, Server: 1,
		Members: map[int64]UnionDuelMember{882025862001: {Account: account, Union: 88}},
		Days:    []UnionDuelDay{{Begin: begin, End: begin + 86400, Scores: map[int64]int64{882025862001: 7}, UnionScores: map[int64]int64{88: 30}}, {Begin: begin + 86400, End: begin + 172800, Scores: map[int64]int64{882025862001: 7}, UnionScores: map[int64]int64{88: 30}}},
		Boxes:   []UnionDuelBox{{Day: 1, NeedPersonScore: 5, NeedGroupScore: 10, Rewards: []UnionDuelReward{{101000, 2}}}, {Day: 1, NeedPersonScore: 7, NeedGroupScore: 20, Rewards: []UnionDuelReward{{101000, 3}}}, {Day: 2, NeedPersonScore: 5, NeedGroupScore: 10, Rewards: []UnionDuelReward{{101000, 2}}}},
	}
	install := func() {
		t.Helper()
		if er := tx(a, func(w, r *storage.Role) error { return writePrivate(w, unionDuelLedgerKey, ledger) }); er != nil {
			t.Fatal(er)
		}
	}
	install()
	abort := errors.New("injected rollback")
	if er := tx(a, func(w, r *storage.Role) error {
		if _, er := e.UnionDuelRewards(w, r, "getGroupReward", 862); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	var success, refused atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := tx(s, func(w, r *storage.Role) error { _, er := e.UnionDuelRewards(w, r, "getGroupReward", 862); return er })
			if er == nil {
				success.Add(1)
			} else if IsRefusal(er) {
				refused.Add(1)
			} else {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if success.Load() != 1 || refused.Load() != 15 {
		t.Fatalf("claim counts %d/%d", success.Load(), refused.Load())
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 5 {
		t.Fatal("duplicate box award")
	}
	claims, err := readPrivate[unionDuelClaims](r, unionDuelLedgerKey)
	if err != nil || claims.Used[1] != 20 {
		t.Fatal("claim not persisted", err)
	}
	// Unmatched alliances can claim boxes, but never paired daily rank rewards.
	now = begin + 86401
	ledger.Days[0].Settled = true
	ledger.Days[0].Ranking = map[int64]UnionDuelRanking{r.ID: {Rank: 1, Rewards: []UnionDuelReward{{101000, 9}}}}
	install()
	if er := tx(a, func(w, r *storage.Role) error {
		_, er := e.UnionDuelRewards(w, r, "getLastRankingReward", 862)
		return er
	}); !IsRefusal(er) {
		t.Fatal("unmatched rank reward", er)
	}
	member := ledger.Members[r.ID]
	member.Enemy = 89
	ledger.Members[r.ID] = member
	install()
	nonce := fmt.Sprintf("%016x%s", now, "12345678901234567890123456789012")
	claimRank := func(w, r *storage.Role) error {
		_, er := e.LimitedReceipt(r, nonce, 1, "unionDuel.getLastRankingReward", map[string]int64{"activityId": 862}, func(c *storage.Role) (any, error) { return e.UnionDuelRewards(w, c, "getLastRankingReward", 862) })
		return er
	}
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := tx(s, claimRank); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if er := tx(a, func(w, r *storage.Role) error {
		r.Set(1052, 999)
		_, er := e.UnionDuelRewards(w, r, "getGroupReward", 862)
		return er
	}); er != nil {
		t.Fatal("locked member lost entitlement on current union change", er)
	}
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 16 {
		t.Fatal("rank replay or daily reset", Get(r, Key(13005, 101000)))
	}
	member.Account = "another-account"
	ledger.Members[r.ID] = member
	install()
	if er := tx(a, func(w, r *storage.Role) error { _, er := e.UnionDuelRewards(w, r, "enter", 862); return er }); !IsRefusal(er) {
		t.Fatal("cross-account roster accepted", er)
	}
}
