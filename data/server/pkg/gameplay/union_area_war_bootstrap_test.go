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

func TestUnionAreaWarBootstrapConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("territory-bootstrap-%d-world", stamp)
	accounts := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("territory-bootstrap-%d-%d", stamp, i)
		accounts = append(accounts, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(5001, 1)
			r.Set(Key(13005, 101000), 10000)
			r.Set(1061, 17)
			if i == 2 {
				r.Set(1061, 29)
			}
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), int64(100*(i+1)))
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		x, y, z := rs[accounts[0]], rs[accounts[1]], rs[accounts[2]]
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: x.ID, Members: map[int64]UnionMember{x.ID: {ID: x.ID, Account: x.Account}, y.ID: {ID: y.ID, Account: y.Account}}}, 72: {ID: 72, Leader: z.ID, Members: map[int64]UnionMember{z.ID: {ID: z.ID, Account: z.Account}}}}})
	})
	if err != nil {
		t.Fatal(err)
	}

	run := func(st *storage.Store, which int, params []UnionAreaWarBuildParam, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, e2 := e.UnionAreaWarBuild(rs[world], rs[accounts[which]], rs, 820, params)
			if e2 != nil {
				return e2
			}
			if abort {
				return errors.New("forced rollback")
			}
			return nil
		})
		return er
	}
	param := func(id, n, c int64) []UnionAreaWarBuildParam {
		return []UnionAreaWarBuildParam{{ID: id, Count: n, PropCount: c, Age: 101}}
	}
	if run(a, 0, param(1, 1, 10), true) == nil {
		t.Fatal("rollback absent")
	}
	r, err := b.LoadOrCreate(accounts[0], makers[accounts[0]])
	if err != nil || Get(r, Key(13005, 101000)) != 10000 || len(r.Data) != 0 {
		t.Fatalf("rollback leaked %v", err)
	}
	var wg sync.WaitGroup
	var successes int
	var mu sync.Mutex
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := run(st, 0, param(1, 1, 10), false)
			if er == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("concurrent duplicate count %d", successes)
	}
	for _, q := range [][]UnionAreaWarBuildParam{param(1, 1, 10), param(1, 2, 1), {{ID: 1, Count: 2, PropCount: 20, Age: 201}}, param(2, 1001, 50050), param(9, 1, 10), param(2, 2, 100)} {
		if er := run(b, 0, q, false); !IsRefusal(er) {
			t.Fatalf("bad request accepted %v", er)
		}
	}
	// Invalid second entry must roll back an otherwise valid first donation.
	if er := run(a, 0, []UnionAreaWarBuildParam{{3, 1, 5, 101}, {3, 3, 15, 101}}, false); !IsRefusal(er) {
		t.Fatal(er)
	}
	if er := run(a, 0, []UnionAreaWarBuildParam{{3, 1, 5, 101}, {3, 2, 10, 101}, {3, 3, 15, 101}}, false); er != nil {
		t.Fatal(er)
	}
	if er := run(b, 0, param(3, 4, 15), false); !IsRefusal(er) {
		t.Fatal("age cap", er)
	}
	if er := run(b, 1, param(3, 1, 5), false); er != nil {
		t.Fatal(er)
	}
	if er := run(a, 0, param(2, 1, 50), true); er == nil {
		t.Fatal("advanced rollback")
	}
	if er := run(b, 0, param(2, 1, 50), false); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		actor := rs[accounts[0]]
		red, re := e.UnionAreaWarRedpoint(rs[world], actor, rs, 820)
		if re != nil {
			return re
		}
		if red.(map[string]any)["data"] != "0001000000" {
			return fmt.Errorf("funded construction red missing: %v", red)
		}
		if Get(actor, Key(13005, 101000)) != 9913 {
			return fmt.Errorf("net debit %d", Get(actor, Key(13005, 101000)))
		}
		out, er := e.UnionAreaWarDonateRank(rs[world], actor, rs, 5, 0)
		if er != nil {
			return er
		}
		if out.(*ActivityRankListResult).RankMsg.MyValue != "15" {
			return fmt.Errorf("rank %v", out)
		}
		period, _, _ := e.activityPeriod()
		for _, scope := range []struct{ p, server, union int64 }{{period + 7*86400, 17, 71}, {period, 29, 71}, {period, 17, 72}} {
			actor.Set(1061, scope.server)
			empty, scopeErr := e.unionAreaWarDonateState(actor, scope.p, scope.union)
			if scopeErr != nil {
				return scopeErr
			}
			if empty.Value != 0 || len(empty.Counts) != 0 {
				return errors.New("period/server/union counter leak")
			}
		}
		actor.Set(1061, 17)

		city, er := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:71")
		if er != nil {
			return er
		}
		if city.Exp != 30 || city.GoodNum != 20 || city.HP != 3000 || city.CurHP != 3000 {
			return fmt.Errorf("city %v", city)
		}
		city.CurHP = 123
		city.Defenders[0].LeftHP = 0
		return writePrivate(rs[world], "union-area-war:city:17:71", city)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := run(c, 0, param(1, 2, 20), false); er != nil {
		t.Fatal(er)
	}
	now = now.Add(24 * time.Hour)
	if er := run(c, 0, param(1, 1, 10), false); er != nil {
		t.Fatal("daily reset", er)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		city, er := readPrivate[*UnionAreaWarCity](rs[world], "union-area-war:city:17:71")
		if er != nil {
			return er
		}
		if city.CurHP != 123 || city.Defenders[0].LeftHP != 0 {
			return errors.New("build healed damaged city")
		}
		out, er := e.UnionAreaWarDonateRank(rs[world], rs[accounts[0]], rs, 5, 0)
		if er != nil {
			return er
		}
		if out.(*ActivityRankListResult).RankMsg.MyValue != "15" {
			return errors.New("daily reset lost total score")
		}
		rs[accounts[0]].Set(Key(13005, 101000), 0)
		red, re := e.UnionAreaWarRedpoint(rs[world], rs[accounts[0]], rs, 820)
		if re != nil {
			return re
		}
		if red.(map[string]any)["data"] != "0000000000" {
			return fmt.Errorf("empty construction red: %v", red)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := run(c, 0, param(2, 1, 50), false); !IsRefusal(er) {
		t.Fatal("funds refusal", er)
	}
	now = now.Add(4 * 24 * time.Hour)
	if er := run(c, 0, param(1, 2, 20), false); !IsRefusal(er) {
		t.Fatal("closed refusal", er)
	}
}
