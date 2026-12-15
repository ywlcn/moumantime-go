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

func TestPeopleAddMySQLConcurrentFreeUse(t *testing.T) {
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
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("people-add-test-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano() % 1000000000000, Account: account, Attributes: map[string]any{}}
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
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.UsePeopleAdd(r) })
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success, denied := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			denied++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || denied != 1 {
		t.Fatalf("free use race success=%d denied=%d", success, denied)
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
	if Get(r, 13002) != 1 || Get(r, 14002) != 300 || Get(r, 15002) != now.Unix() {
		t.Fatal("durable free use state mismatch")
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(5002, 5000)
		r.Set(Key(2004, 142), 1)
		r.Set(Key(2004, 162), 1)
		r.Set(Key(13005, 100002), 1000)
		r.Set(Key(13005, 110124), 3)
		if er := e.SetAutoPeople(r, false, true); er != nil {
			return er
		}
		return e.UseSummonCard(r, 2)
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Second)
	results = make(chan error, 2)
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := store.Transaction(account, initial, func(r *storage.Role) error { return e.SettleProduction(r) })
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	for er := range results {
		if er != nil {
			t.Fatal(er)
		}
	}
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, Key(13005, 100000)) != 330 || Get(r, 7002) != 100 || Get(r, Key(13005, 100002)) != 997 || Get(r, Key(13005, 110124)) != 1 || Get(r, 22002) != 3 {
		t.Fatal("concurrent settlement duplicated/lost assets", err)
	}
}
