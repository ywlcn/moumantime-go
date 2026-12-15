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

func TestTransportConcurrentRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("transport-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91701, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8012), true)
		r.Set(Key(13005, 171301), 100)
		return r
	}
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
	}
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	receipt := func(seq int64, op string, run func(*storage.Role) (any, error)) func(*storage.Role) error {
		return func(r *storage.Role) error { _, err := e.LimitedReceipt(r, nonce, seq, op, seq, run); return err }
	}
	draw := receipt(1, "transport.draw", func(r *storage.Role) (any, error) { return e.Transport(r, "draw", 1, 10, false, nil) })
	if er := tx(a, draw); !IsRefusal(er) {
		t.Fatal("multi draw unlocked too early", er)
	}
	if er := tx(a, func(r *storage.Role) error {
		for i := 0; i < 10; i++ {
			if _, err := e.Transport(r, "draw", 1, 1, false, nil); err != nil {
				return err
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	abort := errors.New("rollback")
	if err = tx(a, func(r *storage.Role) error {
		if er := draw(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	race := func(fn func(*storage.Role) error) {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			s := a
			if i%2 == 1 {
				s = b
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if er := tx(s, fn); er != nil {
					t.Error(er)
				}
			}()
		}
		wg.Wait()
	}
	race(draw)
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	st, err := e.transportState(r)
	if err != nil || st.Draws != 20 || len(st.Logs) != 11 || Get(r, Key(13005, 171301)) != 80 {
		t.Fatal("replay/rollback draw", st, err)
	}
	total := int64(0)
	gifts := map[int64]int64{}
	for id, n := range st.Goods {
		total += n
		gifts[id] = n
		if Get(r, Key(13005, id)) != n {
			t.Fatal("award count")
		}
	}
	if total != 20 {
		t.Fatal("actual collected")
	}
	coin, favor := int64(0), int64(0)
	for id, n := range gifts {
		v, f, er := e.transportGiftValue(id)
		if er != nil {
			t.Fatal(er)
		}
		coin += v * n
		favor += f * n
	}
	gift := receipt(2, "transport.giveGift", func(r *storage.Role) (any, error) { return e.Transport(r, "giveGift", 0, 0, false, gifts) })
	if err = tx(a, func(r *storage.Role) error {
		if er := gift(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	race(gift)
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 171364)) != coin || Get(r, Key(13005, 171365)) != favor || Get(r, 19317) != 20 {
		t.Fatal("gift exact accounting")
	}
	for id, n := range gifts {
		if Get(r, Key(13005, id)) != 0 || Get(r, Key(2317, id)) != n {
			t.Fatal("gift lost collection")
		}
	}
	// A locked region and malformed gift fail without touching other inventory.
	if er := tx(a, receipt(3, "locked", func(r *storage.Role) (any, error) { return e.Transport(r, "draw", 6, 1, false, nil) })); !IsRefusal(er) {
		t.Fatal("locked region", er)
	}
	if er := tx(a, receipt(3, "badgift", func(r *storage.Role) (any, error) {
		return e.Transport(r, "giveGift", 0, 0, false, map[int64]int64{101000: 1})
	})); !IsRefusal(er) {
		t.Fatal("invalid gift", er)
	}
	// Fund a real original high-tier ticket and prove both cost components.
	if err = tx(a, func(r *storage.Role) error { return e.Grant(r, NewAward(), 171302, 1) }); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(account, maker)
	tickets := Get(r, Key(13005, 171302))
	race(receipt(3, "high", func(r *storage.Role) (any, error) { return e.Transport(r, "draw", 1, 1, true, nil) }))
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 171301)) != 79 || Get(r, Key(13005, 171302)) != tickets-1 || Get(r, Key(16317, 7)) != 1 {
		t.Fatal("high draw accounting")
	}
	now = now.Add(7 * 24 * time.Hour)
	if err = tx(a, e.TransportProject); err != nil {
		t.Fatal(err)
	}
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 3317) != 0 || Get(r, 19317) != 0 {
		t.Fatal("new period")
	}
}
