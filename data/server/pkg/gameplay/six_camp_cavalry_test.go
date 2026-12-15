package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampCavalryConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("six-cavalry-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{ID: 2001, Account: acc, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{ID: 2002, Account: world, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		if _, er := e.SixCampBase(rs[world], r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
			return er
		}
		if _, er := e.SixCampMilitary(rs[world], r, "syncPower", gameconfig.Row{"activityId": 812}); er != nil {
			return er
		}
		return e.Grant(r, NewAward(), 110193, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, count int64, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampMilitary(rs[world], rs[acc], "useCavalryItem", gameconfig.Row{"activityId": 812, "useCount": count})
			if er == nil && abort {
				return fmt.Errorf("abort item spend")
			}
			return er
		})
		return er
	}
	if err = call(a, 1, true); err == nil {
		t.Fatal("rollback absent")
	}
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- call(s, 1, false)
		}(i)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		er := <-errs
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate reserve item", wins)
	}
	for _, n := range []int64{0, -1, 1001} {
		if er := call(a, n, false); !IsRefusal(er) {
			t.Fatal("invalid request accepted", n, er)
		}
	}
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 21147) != 1 || Get(r, Key(13005, 110193)) != 0 {
		t.Fatal("reopen reserve mismatch", Get(r, 21147))
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_CAVALRY_FIXTURE"); p != "" {
		snapshot, er := r.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"attributes": snapshot})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(2000 * time.Minute)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.SixCampMilitarySync(rs[acc]); er != nil {
			return er
		}
		return e.Grant(rs[acc], NewAward(), 110193, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := call(a, 1, false); !IsRefusal(er) {
		t.Fatal("full reserves consumed item", er)
	}
	r, err = a.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110193)) != 1 || Get(r, 21147) != Get(r, 25147) {
		t.Fatal("capacity refusal changed inventory")
	}
}
