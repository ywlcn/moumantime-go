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

func TestJoyLifeSkyAchievementDurable(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("sky-achievement-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 20121, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 71)
		r.Set(Key(2004, 5150), true)
		return r
	}
	claim := func(s *storage.Store, ids []int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, x := e.ActivityClaim(r, 817, ids)
			if x == nil && abort {
				return errors.New("forced rollback")
			}
			return x
		})
		return er
	}
	if !IsRefusal(claim(a, []int64{30101}, false)) {
		t.Fatal("unentered granted")
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if !IsRefusal(claim(a, []int64{30101, 30102}, false)) {
		t.Fatal("mixed unmet accepted")
	}
	if claim(a, []int64{30101, 30201}, true) == nil {
		t.Fatal("abort")
	}
	r, err := b.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, realm, power, er := e.joySkyAchievements(r)
	if er != nil || realm != 1001 || power != 310 || len(st.Claimed) != 0 || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("rollback or real counters", realm, power, er)
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := claim(s, []int64{30101, 30201}, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("once", wins.Load())
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, _, _, er = e.joySkyAchievements(r)
	if er != nil || !st.Claimed[30101] || !st.Claimed[30201] || Get(r, Key(13005, 101000)) != 2 || Get(r, Key(2005, 101000)) != 2 {
		t.Fatal("durable grants", er)
	}
	for _, ids := range [][]int64{{}, {30101}, {30202}, {30102, 30102}, {99999}, {30102, 99999}} {
		if !IsRefusal(claim(c, ids, false)) {
			t.Fatal("invalid", ids)
		}
	}
	// Genuine property computation is the authority, including persisted historic maximum.
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, x := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
		if x != nil {
			return x
		}
		joyCivilForge(p).MaxPower = 1000
		return writePrivate(r, joyCivilKey(817), p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = claim(a, []int64{30202, 30203}, false); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 101000)) != 8 {
		t.Fatal("highest power tiers")
	}
	start, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	if !IsRefusal(claim(c, []int64{30102}, false)) {
		t.Fatal("closed")
	}
	now = time.Unix(start+7*86400+1, 0)
	_, realm, power, er = e.joySkyAchievements(r)
	if er != nil || realm != 0 || power != 0 {
		t.Fatal("stale period")
	}
	if !IsRefusal(claim(c, []int64{30201}, false)) {
		t.Fatal("old progress")
	}
	now = time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	r.Set(Key(2004, 5150), false)
	if _, er = e.ActivityClaim(r, 817, []int64{30102}); !IsRefusal(er) {
		t.Fatal("locked")
	}
}
