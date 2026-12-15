package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"sync"
	"testing"
	"time"
)

// A bounded load probe, not a claim about production capacity or browser FPS.
func TestSeaDirectoryMySQLLoad(t *testing.T) {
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
	e := &Engine{Config: cfg}
	prefix := fmt.Sprintf("sea-load-%d", time.Now().UnixNano())
	scope := "\x00" + prefix
	initShared := func() *storage.Role {
		return &storage.Role{ID: 9000000000005, Account: scope, Attributes: map[string]any{}}
	}
	_, err = s.Transaction(scope, initShared, func(r *storage.Role) error {
		index := map[string]*SeaMatch{}
		for i := 0; i < 1000; i++ {
			id := fmt.Sprintf("perf-%d", i)
			index[id] = &SeaMatch{UUID: id, PlayerID: int64(i + 1), ServerID: 1, ShipID: 1, ShipRewardID: 1, EndTime: e.Sec()*1000 + 28800000, TeamType: 5, Giant: "102001", AwardData: &Award{IDs: []int64{Key(13005, 110022)}, Counts: []int64{60}}}
		}
		return writePrivate(r, "sea:active", index)
	})
	if err != nil {
		t.Fatal(err)
	}
	accounts := []string{}
	initials := map[string]func() *storage.Role{}
	for i := 0; i < 5; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		accounts = append(accounts, account)
		initials[account] = func() *storage.Role {
			return &storage.Role{ID: int64(800000 + i), Account: account, Attributes: map[string]any{}}
		}
		_, err = s.Transaction(account, initials[account], func(r *storage.Role) error {
			r.Set(5001, 29)
			r.Set(1061, 1)
			r.Set(Key(2004, 6141), 1)
			return e.Sync(r)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	durations := make(chan time.Duration, 50)
	errors := make(chan error, 50)
	start := time.Now()
	for _, account := range accounts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				before := time.Now()
				_, er := s.TransactionMany(map[string]func() *storage.Role{scope: initShared, account: initials[account]}, func(rs map[string]*storage.Role) error {
					r := rs[account]
					if er := e.Sync(r); er != nil {
						return er
					}
					out, er := e.SeaWorld(rs[scope], r, "getMatchList", nil)
					if er != nil {
						return er
					}
					if len(out.(map[string]any)["list"].([]*SeaMatch)) != 9 {
						return fmt.Errorf("incomplete match page")
					}
					return e.Sync(r)
				})
				durations <- time.Since(before)
				errors <- er
			}
		}()
	}
	wg.Wait()
	close(durations)
	close(errors)
	for er := range errors {
		if er != nil {
			t.Fatal(er)
		}
	}
	values := []time.Duration{}
	for d := range durations {
		values = append(values, d)
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	t.Logf("1000 active fixture voyages, 5 clients, 50 transactions: total=%s p50=%s p95=%s max=%s", time.Since(start), values[25], values[47], values[49])
}
