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

func TestSixCampPeakCheerConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	dir := t.TempDir()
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("peak-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-%d-one", stamp), fmt.Sprintf("peak-%d-two", stamp), fmt.Sprintf("peak-%d-late", stamp)}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, acc := range accounts {
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(Key(2004, 1034), 1)
			r.Set(1061, 1)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Name: "Real A", BuildValue: 20, Leader: rs[accounts[0]].ID, Members: map[int64]UnionMember{rs[accounts[0]].ID: {ID: rs[accounts[0]].ID, Account: accounts[0]}}}, 72: {ID: 72, Name: "Real B", BuildValue: 30, Leader: rs[accounts[1]].ID, Members: map[int64]UnionMember{rs[accounts[1]].ID: {ID: rs[accounts[1]].ID, Account: accounts[1]}}}}})
	}); err != nil {
		t.Fatal(err)
	}

	args := gameconfig.Row{"activityId": 815, "unionId": 71}
	run := func(st *storage.Store, abort bool) error {
		return tx(st, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakCheer(rs[world], rs[accounts[0]], "cheer", args)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
	}
	if er := run(a, false); !IsRefusal(er) {
		t.Fatal("signup accepted", er)
	}
	now = time.Unix(start+24*3600, 0)
	if er := run(a, true); er == nil {
		t.Fatal("rollback missing")
	}
	if er := tx(b, func(rs map[string]*storage.Role) error {
		if Get(rs[accounts[0]], Key(13005, 101000)) != 0 || len(rs[accounts[0]].Data["six-camp-peak:cheer"]) != 0 {
			return errors.New("rollback reward leaked")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := run(st, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate grant", wins.Load())
	}
	c := open()
	defer c.Close()
	if er := run(c, false); !IsRefusal(er) {
		t.Fatal("reopen replay", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		out, er := e.SixCampPeakCheer(rs[world], rs[accounts[0]], "getCheerData", args)
		if er != nil {
			return er
		}
		data := out.(map[string]any)
		if data["myChoice"] != int64(71) || Get(rs[accounts[0]], Key(13005, 101000)) != 1 {
			return errors.New("choice/reward missing")
		}
		found := false
		for _, x := range data["infoList"].([]any) {
			row := x.(map[string]any)
			if row["unionInfo"].(map[string]any)["unionId"] == int64(71) {
				found = true
				if row["selectedCount"] != int64(1) {
					return errors.New("count mismatch")
				}
			}
		}
		if !found {
			return errors.New("target absent")
		}
		_, er = e.SixCampPeakCheer(rs[world], rs[accounts[1]], "cheer", gameconfig.Row{"activityId": 815, "unionId": 999999})
		if !IsRefusal(er) {
			return errors.New("fake target accepted")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	now = time.Unix(start+144*3600+60, 0)
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakCheer(rs[world], rs[accounts[1]], "cheer", args)
		return er
	}); !IsRefusal(er) {
		t.Fatal("closed accepted", er)
	}
	now = time.Unix(start+7*86400+24*3600, 0)
	if er := run(c, false); er != nil {
		t.Fatal("next period", er)
	}
}
