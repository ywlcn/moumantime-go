package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestRocketExploreConcurrentAtomicClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			st, er = storage.OpenConfig(p)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("rocket-explore-%d", time.Now().UnixNano())
	world := account + "-world"
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91840, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8034), true)
		r.Set(1061, 1)
		return r
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		if er := e.Grant(r, NewAward(), 182001, 2); er != nil {
			return er
		}
		return e.RocketRecordMakeScore(r, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, makeEnd, _, _ := e.RocketWindow()
	now = time.Unix(makeEnd+1, 0)
	makers := map[string]func() *storage.Role{account: maker, world: func() *storage.Role { return RocketExploreWorldInitial(world) }}
	tx := func(st *storage.Store, fn func(*storage.Role, *storage.Role) error) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error { return fn(rs[world], rs[account]) })
		return er
	}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	command := func(seq int64, op string, args gameconfig.Row) func(*storage.Role, *storage.Role) error {
		args["activityId"] = RocketActivityID
		return func(w, r *storage.Role) error {
			_, er := e.LimitedReceipt(r, nonce, seq, "rocketExplore."+op, args, func(c *storage.Role) (any, error) { return e.RocketExplore(w, c, nil, op, args) })
			return er
		}
	}
	race := func(fn func(*storage.Role, *storage.Role) error) {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			st := a
			if i%2 != 0 {
				st = b
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if er := tx(st, fn); er != nil {
					t.Error(er)
				}
			}()
		}
		wg.Wait()
	}
	race(command(1, "launchShip", gameconfig.Row{"itemId": int64(182001)}))
	inspect := func(st *storage.Store) {
		t.Helper()
		if er := tx(st, func(w, r *storage.Role) error {
			u, er := e.rocketUniverse(w)
			if er != nil {
				return er
			}
			if len(u.Planets) != 1 || len(u.Players[r.ID].Planets) != 1 || Get(r, Key(13005, 182001)) != 1 || Get(r, Key(13005, 182004)) != 1 {
				return fmt.Errorf("replayed launch changed universe or assets")
			}
			return nil
		}); er != nil {
			t.Fatal(er)
		}
	}
	inspect(a)
	race(command(2, "settlePlanet", gameconfig.Row{"planetId": int64(1)}))
	race(command(3, "claimPioneerAward", gameconfig.Row{"targetPlayerId": int64(91840)}))
	if err = tx(a, func(w, r *storage.Role) error {
		u, er := e.rocketUniverse(w)
		if er != nil {
			return er
		}
		if len(u.Planets[1].Settlers) != 1 || Get(r, Key(13005, 100000)) != 100 || Get(r, Key(13005, 101000)) != 1 {
			return errors.New("replayed visitor rewards")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("rollback after universe mutation")
	err = tx(a, func(w, r *storage.Role) error {
		if er := command(4, "launchShip", gameconfig.Row{"itemId": int64(182001)})(w, r); er != nil {
			return er
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("rollback: %v", err)
	}
	inspect(a)
	c := open()
	defer c.Close()
	inspect(c)
	if err = tx(c, command(5, "settlePlanet", gameconfig.Row{"planetId": int64(1)})); !IsRefusal(err) {
		t.Fatalf("new-sequence duplicate accepted: %v", err)
	}
	claimRank := func(seq, rank int64) func(*storage.Role, *storage.Role) error {
		return func(_, r *storage.Role) error {
			args := map[string]any{"rankTid": rank}
			_, er := e.LimitedReceipt(r, nonce, seq, "activity.getRankReward", args, func(x *storage.Role) (any, error) { return e.RocketRank(x, nil, "getRankReward", args) })
			return er
		}
	}
	if err = tx(a, claimRank(6, 2811)); !IsRefusal(err) {
		t.Fatalf("early rank reward: %v", err)
	}
	_, _, end, _ := e.RocketWindow()
	now = time.Unix(end, 0)
	race(claimRank(7, 2811))
	race(claimRank(8, 2812))
	if err = tx(c, func(_, r *storage.Role) error {
		if Get(r, Key(13005, 101000)) != 201 || Get(r, Key(2017, RocketActivityID*10000+2811)) != 1 || Get(r, Key(2017, RocketActivityID*10000+2812)) != 1 {
			return errors.New("rank award replay or persistence")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
