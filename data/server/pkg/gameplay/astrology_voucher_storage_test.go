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

func TestAstrologyVoucherConcurrentDrawRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	nonce := time.Now().UnixNano()
	account := fmt.Sprint("astrology-voucher-v274-", nonce)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal("open isolated store failed")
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
	first := cfg.Constants.N("ASTROLOGY_FIRST")
	_, err = a.Transaction(account, func() *storage.Role {
		return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		r.Set(Key(2004, 5932), 1)
		r.Set(1061, nonce%1000000000+2000)
		if _, er := e.AstrologyEnter(r); er != nil {
			return er
		}
		return e.Grant(r, NewAward(), 173902, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	rollbackErr := errors.New("injected astrology rollback")
	run := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, func() *storage.Role {
			return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			_, er := e.AstrologyDraw(r, first, 1)
			if er != nil {
				return er
			}
			if abort {
				return rollbackErr
			}
			return nil
		})
		return er
	}
	if err = run(a, true); !errors.Is(err, rollbackErr) {
		t.Fatal("draw did not reach rollback", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 16)
	for i := 0; i < 16; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- run(s, false) }()
	}
	wg.Wait()
	close(ch)
	wins := 0
	for er := range ch {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("one voucher produced wrong success count", wins)
	}
	// Reopen from the authority, not a cached test role.
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		a.Close()
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(account, func() *storage.Role {
		return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
	})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 173902)) != 0 || Get(r, Key(2005, 173902)) != 1 || Get(r, 6320) != 1 || Get(r, Key(5320, first)) != 1 || Get(r, Key(16320, first)) <= 0 {
		t.Fatal("committed draw or rollback not durable")
	}
	t.Log("isolated nonce account: grant1, 16 competing real targeted draws, exactly1 success; injected rollback and authority reopen passed")
}
