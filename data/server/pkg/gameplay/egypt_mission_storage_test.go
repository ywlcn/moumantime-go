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

func TestEgyptMissionMySQLConcurrentFightClaimRollbackAndReopen(t *testing.T) {
	e, now := egyptTestEngine(t)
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
	account := fmt.Sprintf("egypt-mission-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptMissionRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	txn := func(change func(*storage.Role) error) {
		t.Helper()
		if _, err := stores[0].Transaction(account, initial, change); err != nil {
			t.Fatal(err)
		}
	}
	txn(func(r *storage.Role) error { return e.MoveEgyptMission(r, 2, 1) })
	*now = now.Add(2 * time.Second)
	txn(e.ArriveEgyptMission)
	*now = now.Add(3 * time.Second)
	race := func(change func(*storage.Role) error) {
		t.Helper()
		var wg sync.WaitGroup
		ch := make(chan error, 8)
		for n := 0; n < 8; n++ {
			s := stores[n%2]
			wg.Add(1)
			go func() { defer wg.Done(); _, err := s.Transaction(account, initial, change); ch <- err }()
		}
		wg.Wait()
		close(ch)
		for err := range ch {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	race(e.FinishEgyptMissionFight)
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 809)) != 240 || Get(r, Key(2120, 2)) == 0 || Get(r, Key(10120, 2)) == 0 {
		t.Fatal("fight settled repeatedly or did not conquer")
	}
	beforeWood := Get(r, Key(13005, 122002))
	race(func(r *storage.Role) error { _, err := e.ClaimEgyptMissionTiles(r); return err })
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 122002))-beforeWood != 20000 || Get(r, Key(13005, 110208)) != 10 || Get(r, Key(10120, 2)) != 0 {
		t.Fatal("mission reward replay")
	}
	txn(func(r *storage.Role) error { return e.MoveEgyptMission(r, 3, 2) })
	*now = now.Add(2 * time.Second)
	txn(e.ArriveEgyptMission)
	*now = now.Add(3 * time.Second)
	r, err = stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if err := e.FinishEgyptMissionFight(r); err != nil {
			return err
		}
		return errors.New("mission conquest commit abort")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("fight did not reach abort", err)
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
		t.Fatal("abort/reopen changed captured team, losses, ownership, rewards or timers")
	}
	if _, err = reopened.Transaction(account, initial, e.FinishEgyptMissionFight); err != nil {
		t.Fatal("captured fight could not resume after reopen", err)
	}
}
