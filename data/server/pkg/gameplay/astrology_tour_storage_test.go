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

func TestAstrologyTourConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	nonce := time.Now().UnixNano()
	account := fmt.Sprint("astrology-tour-v275-", nonce)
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
	first := int64(174008)
	_, err = a.Transaction(account, func() *storage.Role {
		return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		r.Set(Key(2004, 5932), 1)
		r.Set(1061, nonce%1000000000+2000)
		if _, er := e.AstrologyEnter(r); er != nil {
			return er
		}
		r.Set(Key(2004, 951), 1)
		r.Set(Key(3020, cfg.Tables["Tour"][0].N("tid")), 1)
		r.Set(7321, 29)
		taskStars(e, r, first)
		return e.Grant(r, NewAward(), 101038, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	rollbackErr := errors.New("injected astrology rollback")
	run := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, func() *storage.Role {
			return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			er := astroTour(e, r, false)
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
	if Get(r, Key(13005, 101038)) != 0 || Get(r, 7321) != 30 || Get(r, Key(1320, first)) != 1 || Get(r, 4066) != 1 {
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
	t.Log("isolated nonce: 1 tour energy, 16 real tours, 1 success; task29 to30, star unlock/pending, rollback/reopen passed")
}

func TestAstrologyMonsterConcurrentRollbackReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	weekday := ((e.Sec()+28800)/86400+3)%7 + 1
	var monster int64
	for _, row := range cfg.Tables["Monster"] {
		for _, day := range row.A("days") {
			if gameconfig.Number(day) == weekday {
				monster = row.N("tid")
			}
		}
	}
	nonce := time.Now().UnixNano()
	account := fmt.Sprint("astrology-monster-v275-", nonce)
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
	first := int64(174006)
	_, err = a.Transaction(account, func() *storage.Role {
		return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		r.Set(Key(2004, 5932), 1)
		r.Set(1061, nonce%1000000000+2000)
		if _, er := e.AstrologyEnter(r); er != nil {
			return er
		}
		r.Set(3061, e.Sec())
		r.Set(Key(2004, 2001), 1)
		r.Set(Key(1022, 102001), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(10022, 102001), 10000000)
		r.Set(Key(11022, 102001), 100000000)
		e.MonsterDaily(r)
		r.Set(1077, cfg.Constants.N("MONSTER_COUNT")-1)
		r.Set(5321, 4)
		taskStars(e, r, first)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rollbackErr := errors.New("injected astrology rollback")
	run := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, func() *storage.Role {
			return &storage.Role{Account: account, ID: nonce%1000000000 + 2000, Attributes: map[string]any{}}
		}, func(r *storage.Role) error {
			_, er := e.MonsterFight(r, monster)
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
	if Get(r, 1077) != cfg.Constants.N("MONSTER_COUNT") || Get(r, 5321) != 5 || Get(r, Key(1320, first)) != 1 || Get(r, 5077) != 1 {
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
	t.Log("isolated nonce: 1 remaining monster attempt, 16 real fights, 1 success; task4 to5, star unlock/pending, rollback/reopen passed")
}
