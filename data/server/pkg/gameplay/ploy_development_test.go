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

func ployTestEngine(t *testing.T) *Engine {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tables["PloySmallType"]) == 0 {
		t.Fatal("production PloySmallType not loaded")
	}
	return &Engine{Config: cfg}
}
func ployTestRole() *storage.Role {
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 5005), 1)
	return r
}
func TestPloyDevelopmentCombineEquipStudyAndCollapse(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	id := int64(123000)
	if err := e.GrantPloy(r, NewAward(), id, 8); err != nil {
		t.Fatal(err)
	}
	if err := e.PloyCombine(r, id, 1, false); err != nil {
		t.Fatal(err)
	}
	p, _ := ployRead(r)
	if p[id][1] != 6 || p[id][2] != 1 || Get(r, Key(16122, id)) != 2 || Get(r, 11122) != 1 {
		t.Fatal(p)
	}
	if err := e.PloyCombine(r, 0, 0, true); err != nil {
		t.Fatal(err)
	}
	p, _ = ployRead(r)
	if p[id][1] != 0 || p[id][2] != 4 || Get(r, Key(16122, id)) != 2 {
		t.Fatal("batch recursively merged instead of original one round", p)
	}
	if err := e.PloyEquip(r, id, 2); err != nil || Get(r, Key(3122, 1)) != id || Get(r, Key(2122, 1)) != 2 || Get(r, Key(14122, 1)) != 1 {
		t.Fatal(err)
	}
	if err := e.PloyEquip(r, id, 3); err == nil {
		t.Fatal("equipped absent level")
	}
	items, curves := e.Config.Constants.A("PLOY_SLOT_LEVEL_UP_COST_ID"), e.Config.Constants.A("PLOY_SLOT_LEVEL_UP_COST_LV_TID")
	for i, raw := range items {
		v, err := e.CurveValue(gameconfig.Number(curves[i]), 1)
		if err != nil {
			t.Fatal(err)
		}
		r.Set(Key(13005, gameconfig.Number(raw)), v)
	}
	if err := e.PloySlotLevelUp(r, 1); err != nil || Get(r, Key(14122, 1)) != 2 {
		t.Fatal(err)
	}
	for _, raw := range items {
		if Get(r, Key(13005, gameconfig.Number(raw))) != 0 {
			t.Fatal("incorrect study debit")
		}
	}
	if err := e.PloySlotLevelUp(r, 1); err == nil {
		t.Fatal("study without materials")
	}
	p[id] = map[int64]int64{5: 2, 1: 3}
	r.Set(Key(16122, id), 5)
	if err := writePrivate(r, PloyKey, p); err != nil {
		t.Fatal(err)
	}
	if err := e.PloyCombine(r, id, 5, false); err != nil {
		t.Fatal(err)
	}
	p, _ = ployRead(r)
	if p[id][6] != 1 || p[id][1] != 3 || Get(r, Key(16122, id)) != 6 {
		t.Fatal("deduction transition", p)
	}
	if err := e.GrantPloy(r, NewAward(), id, 2); err != nil {
		t.Fatal(err)
	}
	p, _ = ployRead(r)
	if p[id][6] != 1 || p[id][1] != 5 {
		t.Fatal("post-transition grants", p)
	}
	if err := e.PloyCombine(r, id, 1, false); err == nil {
		t.Fatal("regular combine after deduction unlock")
	}
	if err := e.GrantPloy(r, NewAward(), 123060, 1); err != nil {
		t.Fatal(err)
	}
	if err := e.PloyEquip(r, 123060, 1); err != nil || Get(r, Key(3122, 4)) != 123060 {
		t.Fatal("economy slot", err)
	}
	count := 0
	if err := e.PloyEffects(r, func(effect, arg, value int64) error { count++; return nil }); err != nil || count < 4 {
		t.Fatal("base/study/economy effects", count, err)
	}
	power, err := e.PloyPower(r)
	if err != nil || power <= 0 {
		t.Fatal(power, err)
	}
}
func TestPloyDevelopmentAtomicConcurrentCombineAndReopen(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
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
	account := fmt.Sprintf("ploy-test-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := ployTestRole()
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Account = account
		return r
	}
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error { return e.GrantPloy(r, NewAward(), 123000, 2) }); err != nil {
		t.Fatal(err)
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
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.PloyCombine(r, 123000, 1, false) })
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
		t.Fatal("double consumption", success)
	}
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	items, err := e.PloySnapshot(r)
	if err != nil || len(items) != 1 || len(items[0].LevelCntData) != 1 || items[0].LevelCntData[0].Level != 2 || items[0].LevelCntData[0].Count != 1 {
		t.Fatal(items, err)
	}
	before, _ := json.Marshal(r)
	sentinel := errors.New("injected strategy transaction failure")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.GrantPloy(r, NewAward(), 123000, 2); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	reopened, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(reopened)
	if string(before) != string(after) {
		t.Fatal("strategy rollback/reopen changed committed inventory")
	}
}
