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

func TestJoyLifeCivilShopConcurrentRollbackReopen(t *testing.T) {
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
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, er = storage.OpenConfig(path)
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
	account := fmt.Sprintf("sky-shop-%d", time.Now().UnixNano())
	maker := func() *storage.Role { return &storage.Role{Account: account, ID: 22331, Attributes: map[string]any{}} }
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(Key(2004, 5150), true)
		r.Set(1061, 1)
		r.Set(Key(13005, 101000), 100)
		r.Set(Key(2005, 101000), 100)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	buy := func(s *storage.Store, mid, n int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, er := e.GenericActivityCommand(r, 816, "buyMall", map[string]any{"activityId": int64(816), "mallId": mid, "count": n})
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback purchase")
			}
			return nil
		})
		return er
	}
	if buy(a, 1, 1, true) == nil {
		t.Fatal("abort")
	}
	r, _ := b.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 101000)) != 100 || Get(r, Key(13005, 173107)) != 0 {
		t.Fatal("rollback leaked")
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
			er := buy(s, 2, 1, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 5 {
		t.Fatal("limit winner count", wins.Load())
	}
	if er := buy(a, 1, 20, false); er != nil {
		t.Fatal(er)
	}
	if !IsRefusal(buy(a, 1, 1, false)) {
		t.Fatal("limit replay")
	}
	if !IsRefusal(buy(a, 999, 1, false)) || !IsRefusal(buy(a, 1, 0, false)) {
		t.Fatal("malformed accepted")
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 70 || Get(r, Key(2005, 101000)) != 100 || Get(r, Key(13005, 173107)) != 35 {
		t.Fatal("durable assets")
	}
	_, counts, er := e.joyCivilShopDetail(r)
	if er != nil || counts[0].(map[string]any)["count"] != int64(20) || counts[1].(map[string]any)["count"] != int64(5) {
		t.Fatal("durable count", counts, er)
	}
	beforeEnergy := Get(r, Key(13005, 173112))
	_, err = c.Transaction(account, maker, func(r *storage.Role) error { _, er := e.UseItem(r, 173107, 1, nil, nil); return er })
	if err != nil {
		t.Fatal(err)
	}
	r, err = a.LoadOrCreate(account, maker)
	if err != nil || Get(r, Key(13005, 173107)) != 34 || Get(r, Key(13005, 173112)) != beforeEnergy+5 {
		t.Fatal("purchased item not usable", err)
	}
	start, _, _ := e.activityPeriod()
	now = time.Unix(start+6*86400+3600, 0)
	if !e.JoyLifePublished(r) {
		t.Fatal("settlement shop closed")
	}
	now = time.Unix(start+7*86400+3600, 0)
	_, counts, er = e.joyCivilShopDetail(r)
	if er != nil || counts[0].(map[string]any)["count"] != int64(0) {
		t.Fatal("weekly reset")
	}
	r.Set(Key(13005, 101000), 0)
	if _, er = e.JoyLifeCivilShopBuy(r, map[string]any{"activityId": int64(816), "mallId": int64(1), "count": int64(1)}); !IsRefusal(er) {
		t.Fatal("no balance accepted")
	}
	r.Set(Key(2004, 5150), false)
	if _, er = e.JoyLifeCivilShopBuy(r, map[string]any{"activityId": int64(816), "mallId": int64(1), "count": int64(1)}); !IsRefusal(er) {
		t.Fatal("locked accepted")
	}
}
