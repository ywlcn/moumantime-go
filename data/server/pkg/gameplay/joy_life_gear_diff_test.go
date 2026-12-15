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

func TestJoyLifeGearDifferenceDurability(t *testing.T) {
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
	account := fmt.Sprintf("joy-equipment-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, id int64, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifeEquipmentCommand(r, op, 814, id)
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
	_, err = a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.JoyLifeEnergyUse(r, 814, 30); return er })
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
	if drawn.DiffPowerVal <= 0 {
		t.Fatal("new equipment missing actual power difference")
	}
	saved, er := a.LoadOrCreate(account, maker)
	if er != nil {
		t.Fatal(er)
	}
	p0, er := e.joyLifePractice(saved)
	if er != nil {
		t.Fatal(er)
	}
	_, beforePower := e.joyLifeProperty(p0)
	preview, er := e.JoyLifePracticeCommand(saved, "getUserDataForEnterActivity", 814)
	if er != nil {
		t.Fatal(er)
	}
	if preview.(map[string]any)["userData"].(map[string]any)["tripodEquipment"].(*JoyLifeEquipment).DiffPowerVal != drawn.DiffPowerVal {
		t.Fatal("pending reopen preview diverged")
	}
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
	if gameconfig.Number(equipped.(map[string]any)["powerVal"])-beforePower != drawn.DiffPowerVal {
		t.Fatal("preview differs from actual equip effect")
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
		out, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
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
	p, err := e.joyLifePractice(r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Forge.Draws != 11 || p.Forge.Level != 2 || p.Forge.Pending != nil {
		t.Fatalf("wrong saved forge %+v", p.Forge)
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		out, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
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

func TestJoyLifeGearDifferenceDirections(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	var id, slot int64
	for _, row := range cfg.Tables["JoylifeEquipment"] {
		if row.N("activity_type") == 220 && fmt.Sprint(row["attribute"]) != "" {
			id, slot = row.N("id"), row.N("type")
			break
		}
	}
	if id == 0 {
		t.Fatal("no real equipment config")
	}
	low := &JoyLifeEquipment{EquipmentID: id, BaseLv: 1}
	high := &JoyLifeEquipment{EquipmentID: id, BaseLv: 3}
	p := &JoyLifePractice{StateID: 1001, Forge: &JoyLifeForge{Equipped: map[int64]*JoyLifeEquipment{slot: low}, Pending: high}}
	e.joyLifeRefreshPendingDifference(p)
	positive := high.DiffPowerVal
	if positive <= 0 || p.Forge.Equipped[slot] != low {
		t.Fatal("preview equipped item or wrong improvement", positive)
	}
	p.Forge.Equipped[slot], p.Forge.Pending = high, low
	e.joyLifeRefreshPendingDifference(p)
	if low.DiffPowerVal != -positive {
		t.Fatal("downgrade not inverse", low.DiffPowerVal, positive)
	}
	p.Forge.Pending = &JoyLifeEquipment{EquipmentID: id, BaseLv: 3}
	e.joyLifeRefreshPendingDifference(p)
	if p.Forge.Pending.DiffPowerVal != 0 {
		t.Fatal("identical gear comparison")
	}
}
