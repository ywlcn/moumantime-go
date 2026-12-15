package gameplay

import (
	"encoding/json"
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

func TestSixCampFloorAwardActualEntryConcurrentReopen(t *testing.T) {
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
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			s, er = storage.OpenConfig(f)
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
	one, two, world := fmt.Sprintf("six-floor-%d-one", stamp), fmt.Sprintf("six-floor-%d-two", stamp), fmt.Sprintf("six-floor-%d-world", stamp)
	makers := map[string]func() *storage.Role{}
	for i, acc := range []string{one, two, world} {
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			if acc != world {
				r.Set(Key(2004, 1034), 1)
				r.Set(Key(2021, 1), 101)
				r.Set(Key(55099, 1), 10000)
				r.Set(5001, 1)
			}
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	args := gameconfig.Row{"activityId": 812, "floorId": 10000}
	err = tx(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: rs[one].ID, Members: map[int64]UnionMember{rs[one].ID: {ID: rs[one].ID, Account: one}, rs[two].ID: {ID: rs[two].ID, Account: two}}}}}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		if _, er := e.SixCampGainFloorAward(rs[world], rs[one], args); !IsRefusal(er) {
			return errors.New("unentered qualification rewarded")
		}
		for _, acc := range []string{one, two} {
			if _, er := e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
				return er
			}
			if Get(rs[acc], 47147) != 10000 {
				return errors.New("actual entry max_floor missing")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	claim := func(st *storage.Store, abort bool) error {
		return tx(st, func(rs map[string]*storage.Role) error {
			out, er := e.SixCampGainFloorAward(rs[world], rs[one], args)
			if er != nil {
				return er
			}
			if out.(map[string]any)["awardData"].(*Award).Counts[0] != 5 {
				return errors.New("bad floor award")
			}
			if abort {
				return errors.New("abort award")
			}
			return nil
		})
	}
	if er := claim(a, true); er == nil {
		t.Fatal("rollback missing")
	}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := claim(st, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate award", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(one, makers[one])
	if err != nil || Get(r, Key(13005, 101000)) != 5 || Get(r, Key(46147, 10000)) != 1 {
		t.Fatal("claim reopen mismatch", err)
	}
	err = tx(a, func(rs map[string]*storage.Role) error {
		for _, bad := range []gameconfig.Row{{"activityId": 812, "floorId": 10001}, {"activityId": 812, "floorId": 10002}, {"activityId": 999, "floorId": 10000}} {
			if _, er := e.SixCampGainFloorAward(rs[world], rs[two], bad); !IsRefusal(er) {
				return errors.New("unimplemented promotion rewarded")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	start, _, _ := e.activityPeriod()
	saved := now
	for _, sec := range []int64{start + 3599, start + 144*3600} {
		now = time.Unix(sec, 0)
		if er := tx(a, func(rs map[string]*storage.Role) error {
			if _, er := e.SixCampGainFloorAward(rs[world], rs[two], args); !IsRefusal(er) {
				return errors.New("outside native reward window")
			}
			return nil
		}); er != nil {
			t.Fatal(er)
		}
	}
	now = saved
	if out := os.Getenv("SIX_FLOOR_SEED"); out != "" {
		raw, er := json.Marshal(map[string]any{"account": two, "peer": one, "world": world, "now": now.Unix()})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampDetail(rs[one], 812); er != nil {
			return er
		}
		if Get(rs[one], 47147) != 0 || Get(rs[one], Key(46147, 10000)) != 0 {
			return errors.New("old floor progress crossed week")
		}
		if _, er := e.SixCampGainFloorAward(rs[world], rs[one], args); !IsRefusal(er) {
			return errors.New("old participation regranted")
		}
		return errors.New("rollback period test")
	}); er == nil {
		t.Fatal("period rollback missing")
	}
}
