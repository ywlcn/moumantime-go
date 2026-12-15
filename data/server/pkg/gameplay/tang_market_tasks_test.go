package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTangMarketTasksConditionsRefillRelativeCounterAndStage(t *testing.T) {
	e := ployTestEngine(t)
	r := tangMarketTestRole(t, e, "tang-tasks")
	if Get(r, Key(10135, 0)) != 1 || Get(r, Key(10135, 2)) != 3 {
		t.Fatal("three native slots missing")
	}
	before, _ := json.Marshal(r)
	if _, err := e.TangMarketTasks(r, "setTaskFull", 1); !IsRefusal(err) {
		t.Fatal("forged task completion accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed state")
	}
	if _, err := e.TangMarketFoundation(r, "upgradeBuild", 901); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketTasks(r, "setTaskFull", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketTasks(r, "getTaskAward", 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, 14135) != 1 || Get(r, Key(10135, 0)) != 4 {
		t.Fatal("claim did not advance slot")
	}
	if _, err := e.TangMarketTasks(r, "getTaskAward", 1); !IsRefusal(err) {
		t.Fatal("duplicate claim")
	}
	// Controlled state for task 5's reset_count=true baseline; not a player save.
	r.Set(25135, 8)
	r.Set(Key(1135, 902), 1)
	if _, err := e.TangMarketTasks(r, "getTaskAward", 3); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(10135, 2)) != 5 || Get(r, Key(11135, 5)) != 8 {
		t.Fatal("relative baseline missing")
	}
	if _, err := e.TangMarketTasks(r, "getTaskAward", 5); !IsRefusal(err) {
		t.Fatal("historical hand claims reused")
	}
	r.Set(25135, 9)
	if _, err := e.TangMarketTasks(r, "getTaskAward", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketTasks(r, "getTaskStageAward", 1); !IsRefusal(err) {
		t.Fatal("early stage claim")
	}
	r.Set(14135, 10)
	if _, err := e.TangMarketTasks(r, "getTaskStageAward", 2); !IsRefusal(err) {
		t.Fatal("out-of-order stage claim")
	}
	if _, err := e.TangMarketTasks(r, "getTaskStageAward", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TangMarketTasks(r, "getTaskStageAward", 1); !IsRefusal(err) {
		t.Fatal("stage replay")
	}
}

func TestTangMarketTasksConcurrentClaimRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	account := fmt.Sprintf("tang-tasks-%d", time.Now().UnixNano())
	initial := func() *storage.Role { r := tangMarketTestRole(t, e, account); r.Set(Key(1135, 901), 1); return r }
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("rollback task award")
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.TangMarketTasks(r, "getTaskAward", 1); err != nil {
			return err
		}
		return injected
	}); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil || Get(r, 14135) != 0 || Get(r, Key(13005, 110245)) != 10000 {
		t.Fatal("claim rollback leaked", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.TangMarketTasks(r, "getTaskAward", 1); return err })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("concurrent duplicate reward", success)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, 14135) != 1 || Get(r, Key(13005, 110245)) != 11000 {
		t.Fatal("reopen lost task award", err)
	}
}
