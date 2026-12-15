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

func TestSongRewardsDailyQuotaClockRollbackAndActualAward(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songMarketRole(t, e, "song-ad")
	if _, err := e.SongAdAward(r); !IsRefusal(err) {
		t.Fatal("locked ad awarded", err)
	}
	r.Set(Key(2004, 5904), 1)
	for i := int64(1); i <= 3; i++ {
		a, err := e.SongAdAward(r)
		if err != nil || len(a.IDs) != 1 || a.IDs[0] != Key(13005, 154001) || a.Counts[0] != 2 || Get(r, 22164) != i {
			t.Fatal("original ad reward mismatch", a, err)
		}
	}
	before, _ := json.Marshal(r)
	if _, err := e.SongAdAward(r); !IsRefusal(err) {
		t.Fatal("quota exceeded", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed role")
	}
	now -= 86400
	e.SongRewardDaily(r)
	if Get(r, 22164) != 3 {
		t.Fatal("clock rollback reset quota")
	}
	now += 86400 * 2
	if err := e.SongRefresh(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 22164) != 0 {
		t.Fatal("next day did not refresh original UI counter")
	}
	if _, err := e.SongAdAward(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154001)) != 8 {
		t.Fatal("next-day award not persisted")
	}
	delete(state(r), "song:ad:day")
	r.Set(22164, 3)
	if _, err := e.SongAdAward(r); !IsRefusal(err) {
		t.Fatal("migration reset existing used quota", err)
	}
}

func TestSongRewardsConcurrentQuotaRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("song-ad-%d", time.Now().UnixNano())
	initial := func() *storage.Role { r := songMarketRole(t, e, account); r.Set(Key(2004, 5904), 1); return r }
	saved, err := a.Transaction(account, initial, func(*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(saved)
	injected := errors.New("after ad reward failure")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongAdAward(r); err != nil {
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
		t.Fatal("ad reward rollback failed")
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
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongAdAward(r); return err })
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
	if success != 3 {
		t.Fatal("daily quota race", success)
	}
	reopened := open()
	defer reopened.Close()
	saved, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, 22164) != 3 || Get(saved, Key(13005, 154001)) != 6 {
		t.Fatal("daily quota/award lost", err)
	}
}
