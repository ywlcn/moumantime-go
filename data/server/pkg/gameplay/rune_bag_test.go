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

func TestRunePrayerBagsGenerateRealInstancesAndCapacity(t *testing.T) {
	e := runeTestEngine(t)
	r := runeTestRole()
	for _, id := range []int64{122131, 122132} {
		if err := e.Grant(r, NewAward(), id, 2); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range []int64{122131, 122132} {
		a, err := e.UseItem(r, id, 2, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(a.IDs) != 2 || Get(r, Key(13005, id)) != 0 {
			t.Fatal("bag inventory/debit", id, a)
		}
		d, err := e.RuneSnapshot(r)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range d.Stones[i*2 : i*2+2] {
			if len(s.PropList) != i+1 {
				t.Fatal("bag did not preserve configured property count", id)
			}
		}
	}
	if err := e.Grant(r, NewAward(), 122131, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UseItem(r, 122131, 1, []int64{1}, nil); !IsRefusal(err) || Get(r, Key(13005, 122131)) != 1 {
		t.Fatal("bag target forged or charged invalid input", err)
	}
	if err := e.GrantRuneStone(r, NewAward(), 122101, 996); err != nil {
		t.Fatal(err)
	}
	if _, err := e.UseItem(r, 122131, 1, nil, nil); !IsRefusal(err) || Get(r, Key(13005, 122131)) != 1 {
		t.Fatal("full rune bag lost unopened item", err)
	}
}

func TestRuneBagMySQLConcurrentUseRollbackAndReopen(t *testing.T) {
	e := runeTestEngine(t)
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
	if stores[1] != stores[0] {
		defer stores[1].Close()
	}
	account := fmt.Sprintf("rune-bag-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := runeTestRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Set(Key(13005, 122131), 1)
		r.Set(Key(13005, 122132), 1)
		return r
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for n := 0; n < 8; n++ {
		s := stores[n%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.UseItem(r, 122131, 1, nil, nil); return err })
			results <- err
		}()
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
		t.Fatal("one rune bag opened repeatedly", success)
	}
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.RuneSnapshot(r)
	if err != nil || len(d.Stones) != 1 || Get(r, Key(13005, 122131)) != 0 {
		t.Fatal("concurrent rune bag state", err)
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.UseItem(r, 122132, 1, nil, nil); err != nil {
			return err
		}
		return errors.New("rune bag commit abort")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("bag did not reach abort", err)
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
		t.Fatal("bag debit/new ID changed on rollback/reopen")
	}
}

func TestRuneAllConfiguredRandomBagFamilies(t *testing.T) {
	e := runeTestEngine(t)
	r := runeTestRole()
	var id int64 = 122121
	for family := 0; family < 2; family++ {
		for pieces := int64(1); pieces <= 4; pieces++ {
			item := id + pieces - 1
			if err := e.Grant(r, NewAward(), item, 1); err != nil {
				t.Fatal(item, err)
			}
			if _, err := e.UseItem(r, item, 1, nil, nil); err != nil {
				t.Fatal(item, err)
			}
			d, err := e.RuneSnapshot(r)
			if err != nil || len(d.Stones[len(d.Stones)-1].PropList) != int(pieces) {
				t.Fatal("random rune bag family property count", item, err)
			}
		}
		id = 122131
	}
	if Get(r, 2121) != 2 {
		t.Fatal("four-property bags did not update authoritative red rune history")
	}
}
