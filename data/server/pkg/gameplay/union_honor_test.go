package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestUnionHonorScoreAndClaimEligibility(t *testing.T) {
	e := unionMetadataEngine(t)
	shared, roles, _ := unionMetadataFixture(e)
	r := roles["union-meta-1"]
	r.Set(Key(2004, 6111), 1)
	r.Set(41051, 499)
	// Trophy 160002 is type 1 worth 2000 in cfg556.
	r.Set(Key(40051, 160002), 1)
	score, err := e.UnionHonorScore(r)
	if err != nil || score != 2499 {
		t.Fatal(score, err)
	}
	r.Set(Key(40051, 160002), 0)
	for _, args := range [][2]int64{{1, 1}, {1, 3}, {2, 1}, {1, 999999}} {
		if _, err := e.UnionHonorClaim(shared, r, args[0], args[1]); !IsRefusal(err) {
			t.Fatal(args, err)
		}
	}
	r.Set(41051, 1500)
	r.Set(Key(2004, 6111), 0)
	if _, err := e.UnionHonorClaim(shared, r, 1, 1); !IsRefusal(err) {
		t.Fatal("locked", err)
	}
	r.Set(Key(2004, 6111), 1)
	r.Account = "wrong-owner"
	if _, err := e.UnionHonorClaim(shared, r, 1, 1); !IsRefusal(err) {
		t.Fatal("ownership", err)
	}
	r.Account = "union-meta-1"
	award, err := e.UnionHonorClaim(shared, r, 1, 1)
	if err != nil || len(award.IDs) != 2 || award.IDs[0] != Key(13005, 101000) || award.Counts[0] != 500 || award.Counts[1] != 300 {
		t.Fatal(award, err)
	}
	if Get(r, Key(44051, 1)) != 1 || Get(r, 41051) != 1500 {
		t.Fatal("claim does not consume honor or lose marker")
	}
	if _, err := e.UnionHonorClaim(shared, r, 1, 1); !IsRefusal(err) {
		t.Fatal("duplicate", err)
	}
	r.Set(Key(40051, 160002), 9007199254740991)
	if _, err := e.UnionHonorScore(r); !IsRefusal(err) {
		t.Fatal("overflow", err)
	}
	r.Set(Key(40051, 160002), 0)
	r.Set(Key(40051, 999999), 1)
	if _, err := e.UnionHonorScore(r); !IsRefusal(err) {
		t.Fatal("unknown trophy", err)
	}
}

func TestUnionHonorConcurrentClaimRollbackReopen(t *testing.T) {
	e := unionMetadataEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	prefix := fmt.Sprintf("honor-%d", time.Now().UnixNano())
	actorAccount, sharedAccount := prefix, "\x00"+prefix
	actorID := time.Now().UnixMicro()
	initial := map[string]func() *storage.Role{
		actorAccount: func() *storage.Role {
			r := &storage.Role{ID: actorID, Account: actorAccount, Attributes: map[string]any{}}
			r.Set(Key(2004, 6111), 1)
			r.Set(41051, 1500)
			return r
		},
		sharedAccount: func() *storage.Role {
			r := &storage.Role{ID: actorID + 1, Account: sharedAccount, Attributes: map[string]any{}}
			_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Members: map[int64]UnionMember{actorID: {ID: actorID, Account: actorAccount}}}}})
			return r
		},
	}
	if _, err := a.TransactionMany(initial, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			_, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
				_, err := e.UnionHonorClaim(roles[sharedAccount], roles[actorAccount], 1, 1)
				return err
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("claim successes", success)
	}
	sentinel := errors.New("abort after award")
	_, err := a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		r := roles[actorAccount]
		r.Set(41051, 3000)
		if _, err := e.UnionHonorClaim(roles[sharedAccount], r, 1, 2); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	// Failure on the second reward must also undo the first reward and marker.
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		r := roles[actorAccount]
		r.Set(41051, 3000)
		r.Set(Key(13005, 110021), 9007199254740991)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		_, err := e.UnionHonorClaim(roles[sharedAccount], roles[actorAccount], 1, 2)
		return err
	})
	if !IsRefusal(err) {
		t.Fatal("overflow did not refuse", err)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(actorAccount, initial[actorAccount])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 500 || Get(r, Key(13005, 110008)) != 300 || Get(r, Key(44051, 1)) != 1 || Get(r, Key(44051, 2)) != 0 {
		x, _ := json.Marshal(r)
		t.Fatal("reopened invalid claim/rollback", string(x))
	}
}
