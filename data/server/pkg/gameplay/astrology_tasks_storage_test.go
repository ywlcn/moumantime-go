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

func TestAstrologyTaskProducerConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	nonce := time.Now().UnixNano()
	account := fmt.Sprint("astrology-producer-v274-", nonce)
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
	first := int64(174102)
	_, err = a.Transaction(account, func() *storage.Role {
		return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		r.Set(Key(2004, 5932), 1)
		r.Set(1061, nonce%1000000000+2000)
		if _, er := e.AstrologyEnter(r); er != nil {
			return er
		}
		r.Set(Key(2004, 5005), 1)
		r.Set(16321, 99)
		taskStars(e, r, first)
		return e.Grant(r, NewAward(), 110134, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	rollbackErr := errors.New("injected astrology rollback")
	run := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, func() *storage.Role {
			return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			_, er := e.PloyDraw(r, 1, false)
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
	if Get(r, Key(13005, 110134)) != 0 || Get(r, 16321) != 100 || Get(r, Key(1320, first)) != 1 || Get(r, 4122) != 1 {
		t.Fatal("committed producer or rollback not durable")
	}
	saved, er := readAstrology(r)
	if er != nil {
		t.Fatal(er)
	}
	n := 0
	for _, id := range saved.Pending {
		if id == first {
			n++
		}
	}
	if n != 1 {
		t.Fatal("pending unlock not durable exactly once", n)
	}
	t.Log("isolated nonce: 1 strategy ticket, 16 real draws, 1 success; task99 to100, star unlock/pending, rollback/reopen passed")
}
