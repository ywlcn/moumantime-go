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

func TestFairyRabbitConcurrentRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("rabbit-fast-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 91809, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 8035), true)
		r.Set(Key(13005, 101000), 500)
		return r
	}
	tx := func(s *storage.Store, fn func(*storage.Role) error) error {
		_, er := s.Transaction(account, maker, fn)
		return er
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
	nonce := fmt.Sprintf("%016x%s", now.Unix(), "12345678901234567890123456789012")
	run := func(seq int64, op string) func(*storage.Role) error {
		return func(r *storage.Role) error {
			_, er := e.LimitedReceipt(r, nonce, seq, "fairyRabbit."+op, nil, func(c *storage.Role) (any, error) { return e.FairyRabbit(c, op, nil) })
			return er
		}
	}
	if er := tx(a, func(r *storage.Role) error {
		if _, er := e.FairyRabbit(r, "enter", nil); er != nil {
			return er
		}
		if !IsRefusal(e.FairyRabbitUISetting(r, Key(2337, 846), 1)) {
			return errors.New("early auto enabled")
		}
		for f := int64(1); f <= 3; f++ {
			if _, er := e.FairyRabbit(r, "selectBigReward", map[string]int64{"floor": f, "index": 0, "id": 1}); er != nil {
				return er
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	abort := errors.New("abort")
	if er := tx(a, func(r *storage.Role) error {
		if er := run(1, "draw")(r); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	race(run(1, "draw"))
	r, _ := a.LoadOrCreate(account, maker)
	s, _ := e.rabbitState(r)
	if s.Cuts != 1 || Get(r, Key(13005, 101000)) != 499 {
		t.Fatal("repeated draw")
	}
	for seq := int64(2); seq <= 10; seq++ {
		if er := tx(a, run(seq, "draw")); er != nil {
			t.Fatal(er)
		}
	}
	if er := tx(a, func(r *storage.Role) error { return e.FairyRabbitUISetting(r, Key(2337, 846), 1) }); er != nil {
		t.Fatal(er)
	}
	r, _ = a.LoadOrCreate(account, maker)
	before, _ := e.rabbitState(r)
	money := Get(r, Key(13005, 101000))
	coins := Get(r, Key(13005, 100000))
	fragments := Get(r, Key(13005, 112002))
	race(run(11, "drawAll"))
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := e.rabbitState(r)
	if after.Display != before.Display+1 || len(after.Left) != 36 || after.Cuts <= before.Cuts || Get(r, Key(13005, 101000)) != money-(after.Cuts-before.Cuts) || Get(r, Key(13005, 100000)) != coins+int64(len(before.Left))*100 || Get(r, Key(13005, 112002)) != fragments+5 {
		t.Fatal("batch accounting/replay", before, after)
	}
	if er := tx(a, func(r *storage.Role) error {
		r.Set(Key(13005, 101000), 0)
		_, er := e.FairyRabbit(r, "drawAll", nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("insufficient balance", er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	saved, _ := e.rabbitState(r)
	if saved.Cuts != after.Cuts || Get(r, Key(13005, 101000)) == 0 {
		t.Fatal("failed batch rollback")
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(a, func(r *storage.Role) error { _, er := e.FairyRabbit(r, "enter", nil); return er }); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	reset, _ := e.rabbitState(r)
	if reset.Cuts != 0 || reset.Floor != 1 || len(reset.Choices) != 0 || len(reset.Left) != 36 {
		t.Fatal("period reset")
	}
}
