package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMapChoiceMySQLConcurrentCommit(t *testing.T) {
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
	account := fmt.Sprintf("map-choice-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := &storage.Role{Account: account, Attributes: map[string]any{}}
		r.Set(Key(6010, 30), 1)
		return r
	}
	if _, err = a.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, s := range []*storage.Store{a, b} {
		go func(index int, store *storage.Store) {
			<-start
			_, err := store.Transaction(account, initial, func(r *storage.Role) error { _, er := e.MapChoose(r, 30, int64(index)); return er })
			results <- err
		}(i, s)
	}
	close(start)
	accepted := 0
	for range 2 {
		err := <-results
		if err == nil {
			accepted++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d concurrent choices", accepted)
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
	if Get(r, Key(13005, 100000)) != 20 || Get(r, Key(13005, 100001)) != 5000 || Get(r, Key(6010, 30)) != 4 || Get(r, Key(23010, 30)) != 1 {
		t.Fatal("choice reward duplicated or completion lost")
	}
}
