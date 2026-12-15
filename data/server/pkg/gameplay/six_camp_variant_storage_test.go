package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func variantClaimStores(t *testing.T, e *Engine, world, actor *storage.Role, id int64, op string, args gameconfig.Row, dir string, production *storage.Store) (any, error) {
	t.Helper()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a := production
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	clone := func(r *storage.Role) *storage.Role {
		raw, _ := json.Marshal(r)
		var cp storage.Role
		if er := json.Unmarshal(raw, &cp); er != nil {
			t.Fatal(er)
		}
		return &cp
	}
	makers := map[string]func() *storage.Role{actor.Account: func() *storage.Role { return clone(actor) }, world.Account: func() *storage.Role { return clone(world) }}
	for account, maker := range makers {
		if _, er := a.LoadOrCreate(account, maker); er != nil {
			t.Fatal(er)
		}
	}
	beforeActor, beforeWorld := clone(actor), clone(world)
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), time.Now().UnixNano())
	abort := errors.New("variant forced rollback")
	run := func(s *storage.Store, rollback bool) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.LimitedReceipt(rs[actor.Account], nonce, 1, op, args, func(r *storage.Role) (any, error) { return e.SixCampVariantCommand(rs[world.Account], r, op, args) })
			if er != nil {
				return er
			}
			if rollback {
				return abort
			}
			return nil
		})
		return out, er
	}
	if _, er := run(a, true); !errors.Is(er, abort) {
		t.Fatalf("rollback %v", er)
	}
	ra, er := b.LoadOrCreate(actor.Account, makers[actor.Account])
	if er != nil {
		t.Fatal(er)
	}
	rw, er := b.LoadOrCreate(world.Account, makers[world.Account])
	if er != nil {
		t.Fatal(er)
	}
	for _, item := range []int64{101000, 139002} {
		if Get(ra, Key(13005, item)) != Get(beforeActor, Key(13005, item)) {
			t.Fatal("rolled back award leaked")
		}
	}
	var old, newState any
	json.Unmarshal(beforeWorld.Data[sixCampVariantKey(id, "world")], &old)
	json.Unmarshal(rw.Data[sixCampVariantKey(id, "world")], &newState)
	oldBytes, _ := json.Marshal(old)
	newBytes, _ := json.Marshal(newState)
	if string(oldBytes) != string(newBytes) {
		t.Fatal("rolled back claim or troop cost leaked")
	}
	var wg sync.WaitGroup
	results := make(chan any, 12)
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			out, er := run(s, false)
			if er != nil {
				errs <- er
			} else {
				results <- out
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Fatal(er)
	}
	close(results)
	var out any
	for r := range results {
		out = r
	}
	reopened := open()
	defer reopened.Close()
	ra, er = reopened.LoadOrCreate(actor.Account, makers[actor.Account])
	if er != nil {
		t.Fatal(er)
	}
	rw, er = reopened.LoadOrCreate(world.Account, makers[world.Account])
	if er != nil {
		t.Fatal(er)
	}
	item := int64(101000)
	if id == 861 {
		item = 139002
	}
	if Get(ra, Key(13005, item))-Get(beforeActor, Key(13005, item)) != 10 {
		t.Fatal("duplicate or missing award")
	}
	var prior, after *SixCampVariantWorld
	prior, _ = readPrivate[*SixCampVariantWorld](beforeWorld, sixCampVariantKey(id, "world"))
	after, _ = readPrivate[*SixCampVariantWorld](rw, sixCampVariantKey(id, "world"))
	if id == 861 && prior.Players[actor.ID].Troops[1].Count-after.Players[actor.ID].Troops[1].Count != 1 {
		t.Fatal("duplicate or missing troop cost")
	}
	*actor = *ra
	*world = *rw
	raw, er := json.Marshal(out)
	if er != nil {
		return nil, er
	}
	if op == "getFlyReward" {
		var award Award
		er = json.Unmarshal(raw, &award)
		return &award, er
	}
	if op == "getBorrowReward" {
		var result struct {
			Award       *Award `json:"awardData"`
			Rank, Value int64
		}
		er = json.Unmarshal(raw, &result)
		return map[string]any{"awardData": result.Award, "rank": result.Rank, "value": result.Value}, er
	}
	var result map[string]any
	er = json.Unmarshal(raw, &result)
	t.Logf("variant %d: dual Store 12 same-sequence requests, rollback and reopen, award exactly once", id)
	return result, er
}
