package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func egyptStoneRole() *storage.Role {
	r := egyptTestRole()
	r.Set(1113, 203)
	r.Set(Key(20113, 801), 13)
	r.Set(Key(9113, 4), true)
	r.Set(Key(13005, 122001), 100000)
	r.Set(Key(13005, 122003), 100000)
	return r
}

func TestEgyptTributeMinutesUpgradeCapAndRemainder(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptStoneRole()
	if err := e.UnlockEgyptStone(r, 1); err != nil {
		t.Fatal(err)
	}
	if err := e.UnlockEgyptStone(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(46113, 1)) != 100 {
		t.Fatal("duplicate tribute initialization")
	}
	a, err := e.SettleEgyptStone(r)
	if err != nil || len(a.IDs) != 1 || a.Counts[0] != 1 {
		t.Fatal("initial configured tribute", a, err)
	}
	*now = now.Add(600 * time.Second)
	a, err = e.SettleEgyptStone(r)
	if err != nil || a.Counts[0] != 1 {
		t.Fatal("ten minute old-rate tribute", a, err)
	}
	*now = now.Add(30 * time.Second)
	if err = e.LevelEgyptStone(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(5113, 1)) != 2 || Get(r, Key(13005, 122003)) != 99000 || Get(r, Key(13005, 122001)) != 98000 {
		t.Fatal("tribute upgrade costs")
	}
	*now = now.Add(5 * 24 * time.Hour)
	a, err = e.SettleEgyptStone(r)
	if err != nil || a.Counts[0] != 863 || Get(r, Key(46113, 1)) != 80 {
		t.Fatal("original 72h shared cap or hundredth remainder", a, err, Get(r, Key(46113, 1)))
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var loaded storage.Role
	if err = json.Unmarshal(encoded, &loaded); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SettleEgyptStone(&loaded); !IsRefusal(err) {
		t.Fatal("reopen duplicated tribute", err)
	}
	if err = e.LevelEgyptStone(r, 2); !IsRefusal(err) {
		t.Fatal("locked tribute factory upgrade", err)
	}
	r.Set(Key(46113, 1), 200)
	r.Set(Key(13005, 110207), 29999)
	a, err = e.SettleEgyptStone(r)
	if err != nil || a.Counts[0] != 1 || Get(r, Key(46113, 1)) != 100 {
		t.Fatal("tribute warehouse cap lost pending production", a, err)
	}
	if _, err = e.SettleEgyptStone(r); !IsRefusal(err) || Get(r, Key(46113, 1)) != 100 {
		t.Fatal("full warehouse claim", err)
	}
}

func TestEgyptStoneMySQLConcurrentClaimRollbackAndReopen(t *testing.T) {
	e, _ := egyptTestEngine(t)
	var stores []*storage.Store
	dir := ""
	if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
		for n := 0; n < 2; n++ {
			s, err := storage.OpenConfig(file)
			if err != nil {
				t.Fatal(err)
			}
			stores = append(stores, s)
		}
	} else {
		dir = t.TempDir()
		s, err := storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		stores = []*storage.Store{s, s}
	}
	defer stores[0].Close()
	if stores[0] != stores[1] {
		defer stores[1].Close()
	}
	account := fmt.Sprintf("egypt-stone-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptStoneRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	if _, err := stores[0].Transaction(account, initial, func(r *storage.Role) error { return e.UnlockEgyptStone(r, 1) }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 8)
	for n := 0; n < 8; n++ {
		s := stores[n%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SettleEgyptStone(r); return err })
			ch <- err
		}()
	}
	wg.Wait()
	close(ch)
	success := 0
	for err := range ch {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("tribute claimed repeatedly", success)
	}
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if err := e.LevelEgyptStone(r, 1); err != nil {
			return err
		}
		return errors.New("tribute upgrade commit abort")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("upgrade did not reach abort", err)
	}
	var reopened *storage.Store
	if dir != "" {
		reopened, err = storage.New(dir)
	} else {
		reopened, err = storage.OpenConfig(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	}
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("tribute upgrade debit or cap changed after abort/reopen")
	}
}
