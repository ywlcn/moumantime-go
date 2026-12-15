package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestJoyLifeSkyEquipmentEarnedLuckConcurrencyAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	account := fmt.Sprintf("sky-equipment-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		r.Set(1061, 1)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, id int64, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifeCivilizationEquipmentCommand(r, op, 817, id)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, er
	}
	if _, err = call(a, "tripodDraw", 0, false); !IsRefusal(err) {
		t.Fatal("unearned draw", err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		if er != nil {
			return er
		}
		_, er = e.JoyLifeCivilizationEnergyUse(r, 817, 30)
		r.Set(Key(13005, 173108), int64(7))
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "tripodDraw", 0, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	var winner any
	var mu sync.Mutex
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			out, er := call(s, "tripodDraw", 0, false)
			if er == nil {
				mu.Lock()
				winner = out
				mu.Unlock()
			}
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for er := range results {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatalf("draw wins %d", wins)
	}
	drawn := winner.(map[string]any)["equipment"].(*JoyLifeEquipment)
	id := drawn.EquipmentID
	if _, err = call(a, "equipmentReplace", id+99999, false); !IsRefusal(err) {
		t.Fatal("forged equipment", err)
	}
	if _, err = call(a, "equipmentReplace", id, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	equipped, err := call(a, "equipmentReplace", id, false)
	if err != nil {
		t.Fatal(err)
	}
	if equipped.(map[string]any)["tripodEquipment"].(*JoyLifeEquipment).EquipmentID != 0 {
		t.Fatal("first replace created equipment")
	}
	reopened := open()
	defer reopened.Close()
	if _, err = call(reopened, "equipmentReplace", id, false); !IsRefusal(err) {
		t.Fatal("duplicate equip", err)
	}
	_, err = reopened.Transaction(account, maker, func(r *storage.Role) error {
		out, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		if er != nil {
			return er
		}
		u := out.(map[string]any)["userData"].(map[string]any)
		if len(u["equipmentList"].([]any)) != 1 || u["luckPoint"].(int64) != 29 {
			t.Fatalf("reopen lost equip/luck %v", u)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		out, er := call(a, "tripodDraw", 0, false)
		if er != nil {
			t.Fatal(er)
		}
		eq := out.(map[string]any)["equipment"].(*JoyLifeEquipment)
		if _, er = call(a, "equipmentRecycle", eq.EquipmentID, false); er != nil {
			t.Fatal(er)
		}
		if _, er = call(b, "equipmentRecycle", eq.EquipmentID, false); !IsRefusal(er) {
			t.Fatal("duplicate recycle", er)
		}
	}
	if _, err = call(a, "tripodUpgrade", 0, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	out, err := call(a, "tripodUpgrade", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["tripodLv"].(int64) != 2 {
		t.Fatal(out)
	}
	r, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.joyCivilState(r, 817, false)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 173108)) != 7 {
		t.Fatal("263 material consumed by 274")
	}
	other, er := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
	if er != nil || other != nil {
		t.Fatal("263 state contaminated", er)
	}
	if p.Forge.Draws != 11 || p.Forge.Level != 2 || p.Forge.Pending != nil {
		t.Fatalf("wrong saved forge %+v", p.Forge)
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		out, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
		if er != nil {
			return er
		}
		u := out.(map[string]any)["userData"].(map[string]any)
		if len(u["equipmentList"].([]any)) != 0 || u["drawTimes"].(int64) != 0 {
			t.Fatal("old equipment leaked into new event")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
