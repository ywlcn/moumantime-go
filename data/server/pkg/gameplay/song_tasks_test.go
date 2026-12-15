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

func TestSongTasksActualHoldingsNotForgedFlagAndResetBaseline(t *testing.T) {
	e := ployTestEngine(t)
	r := songMarketRole(t, e, "song-task")
	if err := e.SongTaskSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 27164) != 1 {
		t.Fatal("missing first task")
	}
	r.Set(29164, true)
	before, _ := json.Marshal(r)
	if _, err := e.SongTask(r, true); !IsRefusal(err) {
		t.Fatal("forged full flag accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal mutated role")
	}
	if err := e.Grant(r, NewAward(), 154037, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SongTask(r, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, 29164) != 1 || Get(r, 84164) != 30 {
		t.Fatal("actual holdings not projected")
	}
	out, err := e.SongTask(r, true)
	if err != nil {
		t.Fatal(err)
	}
	a := out.(*Award)
	if len(a.IDs) != 1 || a.IDs[0] != Key(13005, 154001) || a.Counts[0] != 5 || Get(r, 27164) != 2 || Get(r, 85164) != 1 {
		t.Fatal("reward/advance mismatch", a)
	}
	if _, err := e.SongTask(r, true); !IsRefusal(err) {
		t.Fatal("duplicate rewarded", err)
	}
	r.Set(2164, 21)
	if _, err := e.SongTask(r, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, 27164) != 3 || Get(r, Key(13005, 154001)) != 15 {
		t.Fatal("arrival condition reward")
	}
	// Every real table condition must have a known evaluator. No task is marked
	// complete solely because its condition is unsupported.
	for _, row := range e.Config.Tables["SongTask"] {
		if _, err := e.Value(r, row["need_con"]); err != nil {
			t.Fatalf("task %d: %v", row.N("tid"), err)
		}
	}
	var reset int64
	for _, row := range e.Config.Tables["SongTask"] {
		if row.N("type") == 264 {
			reset = row.N("tid")
			break
		}
	}
	if reset == 0 {
		t.Fatal("real distance task missing")
	}
	r.Set(27164, reset-1)
	prev := e.Config.Get("SongTask", reset-1)
	r.Set(35164, 100000000)
	r.Set(71164, 3000000)
	r.Set(28164, 0)
	if done, err := e.Check(r, prev["need_con"], 0); !done || err != nil {
		t.Fatal("fixture predecessor not complete", err)
	} else {
		if _, err := e.SongTask(r, true); err != nil {
			t.Fatal(err)
		}
		if Get(r, 28164) != 100000000 {
			t.Fatal("reset did not capture real counter")
		}
	}
	r.Set(27164, 6088)
	if _, err := e.SongTask(r, true); !IsRefusal(err) {
		t.Fatal("terminal repeated award", err)
	}
}

func TestSongTasksConcurrentRewardRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("song-tasks-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songMarketRole(t, e, account)
		if err := e.Grant(r, NewAward(), 154037, 30); err != nil {
			t.Fatal(err)
		}
		return r
	}
	saved, err := a.Transaction(account, initial, func(*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(saved)
	injected := errors.New("after reward injection")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTask(r, true); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, err = b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("reward rollback changed role")
	}
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTask(r, true); return err })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	n := 0
	for err := range results {
		if err == nil {
			n++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("duplicate task reward", n)
	}
	reopened := open()
	defer reopened.Close()
	saved, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, 27164) != 2 || Get(saved, Key(13005, 154001)) != 5 {
		t.Fatal("reward or progress lost", err)
	}
}
