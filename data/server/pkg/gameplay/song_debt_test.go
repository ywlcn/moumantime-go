package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSongDebtConcurrentCreditRepaymentRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	account := fmt.Sprintf("song-debt-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songTravelRole(t, e, account)
		r.Set(12164, 500)
		r.Set(Key(13005, 154002), 10)
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r, _ := b.LoadOrCreate(account, initial)
	before, _ := json.Marshal(r)
	injected := errors.New("after debt repair")
	_, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongDevelopment(r, "repairCar", gameconfig.Row{"count": int64(500)}); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, _ = b.LoadOrCreate(account, initial)
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("credit rollback changed cash/debt/durability")
	}
	concurrent := func(fn func(*storage.Role) error) {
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
				_, err := s.Transaction(account, initial, fn)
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
			t.Fatal("duplicate operation", success)
		}
	}
	concurrent(func(r *storage.Role) error {
		_, err := e.SongDevelopment(r, "repairCar", gameconfig.Row{"count": int64(500)})
		return err
	})
	r, err = a.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); return err })
	if err != nil {
		t.Fatal(err)
	}
	now = Get(r, 3164) + Get(r, 4164)
	before, _ = json.Marshal(r)
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTravel(r, "arriveCity", nil, 0); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, _ = b.LoadOrCreate(account, initial)
	after, _ = json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("repayment rollback changed debt/dividend")
	}
	concurrent(func(r *storage.Role) error { _, err := e.SongTravel(r, "arriveCity", nil, 0); return err })
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(r, 50164) != 0 || Get(r, Key(13005, 154002)) <= 0 || Get(r, 46164) != 1 || Get(r, 67164) != 1 {
		t.Fatal("debt settlement not durable", err)
	}
}

func TestSongDebtRepairAndRealDividendRepayment(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "debt-real")
	r.Set(12164, 500)
	r.Set(Key(13005, 154002), 10)
	out, err := e.SongDevelopment(r, "repairCar", gameconfig.Row{"count": int64(500)})
	if err != nil {
		t.Fatal(err)
	}
	if out != int64(590) || Get(r, 50164) != 590 || Get(r, 12164) != 0 || Get(r, Key(13005, 154002)) != 0 {
		t.Fatal("credit repair did not account for actual cash", out, Get(r, 50164))
	}
	if _, err = e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal("debt blocked legitimate travel", err)
	}
	now = Get(r, 3164) + Get(r, 4164)
	result, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := result.(*SongArrival)
	var net int64
	for _, v := range a.CityDividendList {
		net += v.Money
	}
	if Get(r, 50164) != 0 || net <= 0 || Get(r, Key(13005, 154002)) != net {
		t.Fatal("dividend repayment not settled", Get(r, 50164), net)
	}
	if _, err = e.SongTravel(r, "arriveCity", nil, 0); !IsRefusal(err) {
		t.Fatal("arrival duplicate accepted", err)
	}
}
func TestSongDebtFullyWithheldDividendOriginalZeroReceipt(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "debt-zero")
	r.Set(50164, 1000000)
	money := Get(r, Key(13005, 154002))
	before := Get(r, 36164)
	if _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	now = Get(r, 3164) + Get(r, 4164)
	result, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := result.(*SongArrival)
	if Get(r, 50164) >= 1000000 || Get(r, 36164) <= before || Get(r, Key(13005, 154002)) != money || len(a.AwardData.Counts) < 1 || a.AwardData.Counts[0] != 0 {
		t.Fatal("withheld dividend receipt or counter mismatch", a)
	}
	for _, v := range a.CityDividendList {
		if v.Money != 0 {
			t.Fatal("net city dividend displayed gross")
		}
	}
}
