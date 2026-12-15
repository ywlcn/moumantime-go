package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func runeTestRole() *storage.Role {
	r := buildRemainingRole()
	r.Set(Key(2004, 2047), 1)
	r.Set(Key(2004, 2050), 1)
	r.Set(3098, 99)
	r.Set(4098, 99)
	r.Set(Key(13005, 110209), 10000)
	r.Set(Key(13005, 110208), 10000)
	return r
}
func runeTestEngine(t *testing.T) *Engine {
	e := buildRemainingEngine(t)
	if len(e.Config.Tables["RuneStone"]) != 16 {
		t.Fatal("production loader missing rune tables")
	}
	return e
}

func TestRuneBoxGeometryTotemAndExactEffects(t *testing.T) {
	e := runeTestEngine(t)
	r := runeTestRole()
	if err := e.UnlockRuneBox(r, 2); !IsRefusal(err) {
		t.Fatal("box chain bypass", err)
	}
	if err := e.UnlockRuneBox(r, 1); err != nil {
		t.Fatal(err)
	}
	if err := e.GrantRuneStone(r, NewAward(), 122101, 2); err != nil {
		t.Fatal(err)
	}
	if err := e.GrantRuneStone(r, NewAward(), 122102, 1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, box, pos int64
		ok           bool
	}{{1, 1, 15, false}, {1, 1, 5, false}, {1, 1, 14, true}, {2, 1, 14, false}, {3, 1, 15, true}} {
		err := e.InlayRuneStone(r, tc.id, tc.box, tc.pos)
		if (err == nil) != tc.ok {
			t.Fatalf("inlay %+v %v", tc, err)
		}
	}
	if err := e.UnlockRuneTiled(r, 1, 5); err != nil {
		t.Fatal(err)
	}
	if err := e.UnlockRuneTiled(r, 1, 5); err != nil || Get(r, Key(13005, 110209)) != 9999 {
		t.Fatal("tile replay", err)
	}
	if err := e.UnlockRuneTiled(r, 1, 14); !IsRefusal(err) {
		t.Fatal("already-free tile charged", err)
	}
	for _, tile := range []int64{23, 27} {
		if err := e.UnlockRuneTiled(r, 1, tile); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.UnlockRuneBox(r, 2); err != nil {
		t.Fatal(err)
	}
	if value, err := e.RuneBoxUnlockedCount(r, 1); err != nil || value != 3 {
		t.Fatal(value, err)
	}
	coins := Get(r, Key(13005, 101000))
	if err := e.ChangeRuneTotem(r, 2, 1); err != nil || Get(r, Key(13005, 101000)) != coins {
		t.Fatal("first totem free", err)
	}
	if err := e.ChangeRuneTotem(r, 2, 2); err != nil || Get(r, Key(13005, 101000)) != coins-200 {
		t.Fatal("totem exchange", err)
	}
	if err := e.ChangeRuneTotem(r, 2, 0); err != nil {
		t.Fatal(err)
	}
	data, _ := e.RuneSnapshot(r)
	want := map[[2]int64]int64{}
	for _, s := range data.Stones {
		if s.Box == 1 {
			for _, p := range s.PropList {
				piece := e.Config.Get("RuneStonePiece", p.Tid)
				want[[2]int64{piece.N("effect"), piece.N("soldier_type")}] += p.Value
			}
		}
	}
	got := map[[2]int64]int64{}
	if err := e.RuneEffects(r, func(effect, arg, value int64) error { got[[2]int64{effect, arg}] += value; return nil }); err != nil {
		t.Fatal(err)
	}
	for key, value := range want {
		if got[key] != value {
			t.Fatal("active piece effect missing", key, value, got[key])
		}
	}
	if got[[2]int64{6008, 103}] != 2 || got[[2]int64{6008, 104}] != 2 || got[[2]int64{6006, 0}] != 38000 {
		t.Fatal("resonance", got)
	}
	team := &battle.Team{}
	if err := e.RuneTeam(r, team); err != nil || team.Bonuses[103] != 2 || team.Leadership != 38000 {
		t.Fatal("actual battle team effects", err, team)
	}
	if err := e.UnloadRuneStone(r, 1); err != nil {
		t.Fatal(err)
	}
	data, _ = e.RuneSnapshot(r)
	if runeStone(&data, 1).Box != 0 {
		t.Fatal("unload")
	}
}

func TestRuneCompoundRefreshUniqueIDsAndReopen(t *testing.T) {
	e := runeTestEngine(t)
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	initial := runeTestRole
	mutate := func(change func(*storage.Role) error) *storage.Role {
		t.Helper()
		r, err := store.Transaction("rune-flow", initial, change)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := mutate(func(r *storage.Role) error { return e.GrantRuneStone(r, NewAward(), 122101, 12) })
	if err := e.LockRuneStone(r, 1, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CompoundRuneStone(r, []int64{1, 2, 3}, false); !IsRefusal(err) {
		t.Fatal("locked material consumed", err)
	}
	if _, err := e.CompoundRuneStone(r, []int64{2, 2, 3}, false); !IsRefusal(err) {
		t.Fatal("duplicate material consumed", err)
	}
	// Pin only the in-memory probability fixture, preserving original cfg files.
	e.Config.Constants["CompoundStoneRate"] = []any{int64(1000), int64(1000), int64(1000)}
	var compound RuneStoneInfo
	r = mutate(func(r *storage.Role) error {
		var err error
		compound, err = e.CompoundRuneStone(r, []int64{1, 2, 3}, false)
		return err
	})
	if compound.ID != 13 || len(compound.PropList) != 2 {
		t.Fatal("compound output", compound)
	}
	oldValues := append([]RuneProp{}, compound.PropList...)
	var preview []int64
	r = mutate(func(r *storage.Role) error {
		var err error
		preview, err = e.RefreshRuneStone(r, compound.ID)
		return err
	})
	data, _ := e.RuneSnapshot(r)
	pending := runeStone(&data, compound.ID)
	for i, p := range pending.PropList {
		if p.Value != oldValues[i].Value || p.ReplaceValue != preview[i] {
			t.Fatal("preview changed active property")
		}
	}
	if Get(r, Key(13005, 110208)) != 9950 || Get(r, 4121) != 1 {
		t.Fatal("refresh fee/counter")
	}
	r = mutate(func(r *storage.Role) error { return e.ReplaceRuneStoneProp(r, compound.ID) })
	data, _ = e.RuneSnapshot(r)
	for i, p := range runeStone(&data, compound.ID).PropList {
		if p.Value != preview[i] || p.ReplaceValue != 0 {
			t.Fatal("confirm did not consume preview")
		}
	}
	if err := e.ReplaceRuneStoneProp(r, compound.ID); !IsRefusal(err) {
		t.Fatal("preview replay", err)
	}
	e.Config.Constants["CompoundStoneRate"] = []any{int64(0), int64(0), int64(0)}
	var batch RuneCompoundResult
	r = mutate(func(r *storage.Role) error {
		var err error
		batch, err = e.OneKeyCompoundRune(r, 1, 3, true, false)
		return err
	})
	if batch.CompoundTimes != 4 || len(batch.NewStoneList) != 1 || len(batch.CostList) != 12 {
		t.Fatalf("failed-stone recycling %+v", batch)
	}
	before, _ := json.Marshal(r)
	_, err = store.Transaction("rune-flow", initial, func(r *storage.Role) error {
		if err := e.GrantRuneStone(r, NewAward(), 122110, 1); err != nil {
			return err
		}
		return errors.New("injected rune abort")
	})
	if err == nil {
		t.Fatal("abort not injected")
	}
	opened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	loaded, err := opened.LoadOrCreate("rune-flow", nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(loaded)
	if string(before) != string(after) {
		t.Fatal("rollback or reopen changed rune state")
	}
	data, _ = e.RuneSnapshot(loaded)
	if data.MaxStoneID != 17 || len(data.Stones) != 2 {
		t.Fatal("IDs reused or stale materials restored", data.MaxStoneID, len(data.Stones))
	}
}

func TestRuneFuseSameColorProtectionAndInventoryLimit(t *testing.T) {
	e := runeTestEngine(t)
	r := runeTestRole()
	if err := e.GrantRuneStone(r, NewAward(), 122110, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CompoundRuneStone(r, []int64{1, 2}, true); err != nil {
		t.Fatal(err)
	}
	data, _ := e.RuneSnapshot(r)
	if len(data.Stones) != 9 || data.MaxStoneID != 11 || Get(r, 3121) != 1 {
		t.Fatal("fuse counters or unique ID")
	}
	if err := e.GrantRuneStone(r, NewAward(), 122103, 3); err != nil {
		t.Fatal(err)
	}
	data, _ = e.RuneSnapshot(r)
	for i := range data.Stones {
		if len(data.Stones[i].PropList) == 2 {
			for n := range data.Stones[i].PropList {
				data.Stones[i].PropList[n].Tid = 1
			}
		}
	}
	if err := e.runeSave(r, data); err != nil {
		t.Fatal(err)
	}
	if _, err := e.OneKeyCompoundRune(r, 2, 1, false, true); !IsRefusal(err) {
		t.Fatal("same-color protection ignored", err)
	}
	if err := e.GrantRuneStone(r, NewAward(), 122101, 1000); !IsRefusal(err) {
		t.Fatal("inventory limit not enforced", err)
	}
}

func TestRuneEquippedPropertiesReachRealGiantAndRemainStable(t *testing.T) {
	e := runeTestEngine(t)
	r := runeTestRole()
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(2022, 102001), 1)
	if err := e.UnlockRuneBox(r, 1); err != nil {
		t.Fatal(err)
	}
	if err := e.GrantRuneStone(r, NewAward(), 122101, 1); err != nil {
		t.Fatal(err)
	}
	d, _ := e.RuneSnapshot(r)
	d.Stones[0].PropList = []RuneProp{{Tid: 1, Value: 100}}
	if err := e.runeSave(r, d); err != nil {
		t.Fatal(err)
	}
	before, err := e.combatGiant(r, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.InlayRuneStone(r, 1, 1, 14); err != nil {
		t.Fatal(err)
	}
	after, err := e.combatGiant(r, 102001, 1)
	if err != nil || after.Attack <= before.Attack {
		t.Fatal("rune attack did not reach combat", err, before.Attack, after.Attack)
	}
	wire, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var loaded storage.Role
	if err := json.Unmarshal(wire, &loaded); err != nil {
		t.Fatal(err)
	}
	if err := e.RuneSync(&loaded); err != nil {
		t.Fatal(err)
	}
	reloaded, err := e.combatGiant(&loaded, 102001, 1)
	if err != nil || reloaded.Attack != after.Attack {
		t.Fatal("rune reload stacked or lost effect", err)
	}
}

func TestRuneConcurrentRefreshRollbackAndMySQLRecovery(t *testing.T) {
	e := runeTestEngine(t)
	var stores []*storage.Store
	var dir string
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
	account := fmt.Sprintf("rune-race-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := runeTestRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Set(Key(13005, 110208), 50)
		return r
	}
	if _, err := stores[0].Transaction(account, initial, func(r *storage.Role) error { return e.GrantRuneStone(r, NewAward(), 122101, 1) }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for n := 0; n < 8; n++ {
		s := stores[n%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.RefreshRuneStone(r, 1); return err })
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	passed := 0
	for err := range results {
		if err == nil {
			passed++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if passed != 1 {
		t.Fatalf("refresh charged %d times", passed)
	}
	r, err := stores[1].LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := e.RuneSnapshot(r)
	if Get(r, 4121) != 1 || Get(r, Key(13005, 110208)) != 0 || snapshot.Stones[0].PropList[0].ReplaceValue == 0 {
		t.Fatal("refresh transaction")
	}
	before, _ := json.Marshal(r)
	_, err = stores[0].Transaction(account, initial, func(r *storage.Role) error {
		if err := e.ReplaceRuneStoneProp(r, 1); err != nil {
			return err
		}
		return errors.New("rune confirmation commit failure")
	})
	if err == nil {
		t.Fatal("abort missing")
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
		t.Fatal("rune failed commit or recovery changed preview")
	}
}
