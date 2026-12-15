package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTradeMySQLConcurrentSettlement(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	stamp := time.Now().UnixNano()
	account := fmt.Sprintf("trade-mysql-%d", stamp)
	init := func() *storage.Role {
		r := &storage.Role{ID: stamp, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 998), true)
		r.Set(Key(1126, 1), true)
		r.Set(Key(3126, 1), 10004)
		r.Set(5001, 29)
		return r
	}
	_, err = s.Transaction(account, init, func(r *storage.Role) error { _, err := e.Trade(r, "trade", nil); return err })
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(20 * time.Minute)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction(account, init, func(r *storage.Role) error { _, err := e.Trade(r, "settleAward", nil); return err })
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	success, refused := 0, 0
	for err := range errs {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || refused != 1 {
		t.Fatalf("concurrent settlement success=%d refused=%d", success, refused)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(account, init)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi, _, err := e.tradeIncome(r)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100011)) != lo[1]+(hi[1]-lo[1])/2 || Get(r, Key(13005, 110121)) != 4 || Get(r, 10126) != 0 || Get(r, 22126) != 1 {
		t.Fatal("duplicate/missing persisted settlement")
	}
	t.Log("real MySQL concurrent settlement granted once; Redis-backed reopen preserved coins, orders, counters and next round")
}
