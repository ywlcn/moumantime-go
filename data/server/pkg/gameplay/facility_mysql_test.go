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

func TestFacilityMySQLConcurrentUnlock(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	account := fmt.Sprintf("facility-test-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := &storage.Role{ID: time.Now().UnixNano() % 1000000000000, Account: account, Attributes: map[string]any{}}
		r.Set(Key(3020, 403), 1)
		r.Set(Key(4020, 403), 2300)
		return r
	}
	if _, err = a.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, s := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := s.Transaction(account, initial, func(r *storage.Role) error { return e.UnlockFacility(r, 10301) })
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	success, denied := 0, 0
	for er := range results {
		if er == nil {
			success++
		} else if IsRefusal(er) {
			denied++
		} else {
			t.Fatal(er)
		}
	}
	if success != 1 || denied != 1 {
		t.Fatalf("unlock race %d/%d", success, denied)
	}
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(29020, 10301)) != 1 || Get(r, Key(4020, 403)) != 2300 {
		t.Fatal("unlock or workers changed after reload")
	}
}
