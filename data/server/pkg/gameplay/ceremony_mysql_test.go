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

func TestCeremonyMySQLSeatAndSettlement(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	second, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	stamp := time.Now().UnixNano()
	shared := fmt.Sprintf("ceremony-registry-test-%d", stamp)
	owner := fmt.Sprintf("ceremony-owner-test-%d", stamp)
	guests := []string{fmt.Sprintf("ceremony-a-test-%d", stamp), fmt.Sprintf("ceremony-b-test-%d", stamp)}
	init := map[string]func() *storage.Role{}
	for i, account := range append([]string{shared, owner}, guests...) {
		id := stamp%1000000000000 + int64(i) + 10000000000
		init[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(5001, 47)
			r.Set(Key(2004, 168), true)
			r.Set(Key(13005, 110196), 1)
			return r
		}
	}
	call := func(store *storage.Store, account, op string, args map[string]any) (any, error) {
		var out any
		_, err := store.TransactionMany(map[string]func() *storage.Role{shared: init[shared], account: init[account]}, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.CeremonyCommand(rs[shared], rs[account], op, args)
			return err
		})
		return out, err
	}
	out, err := call(s, owner, "start", map[string]any{"itemCount": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	room := out.(map[string]any)["roomId"].(int64)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i, account := range guests {
		store := []*storage.Store{s, second}[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := call(store, account, "join", map[string]any{"roomId": room, "index": int64(2), "targetId": int64(0)})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	ok, refused := 0, 0
	for err := range errs {
		if err == nil {
			ok++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatal("same-seat concurrency", ok, refused)
	}
	now = now.Add(time.Hour)
	counts := make(chan int, 2)
	errs = make(chan error, 2)
	for _, store := range []*storage.Store{s, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := call(store, owner, "settle", nil)
			errs <- err
			if err == nil {
				counts <- len(out.([]any))
			}
		}()
	}
	wg.Wait()
	close(errs)
	close(counts)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	paid := 0
	for n := range counts {
		paid += n
	}
	if paid != 1 {
		t.Fatal("duplicate or lost settlement", paid)
	}
	reopen, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopen.Close()
	r, err := reopen.LoadOrCreate(owner, init[owner])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110197)) != 14400 || Get(r, Key(13005, 110196)) != 0 || Get(r, 3109) != 14400 || Get(r, 4109) != 0 {
		t.Fatal("persisted ceremony reward/cost state")
	}
	t.Log("two MySQL/Redis store instances: one same-seat winner, one settlement payout, durable reopen verified")
}
