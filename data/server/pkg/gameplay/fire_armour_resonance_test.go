//go:build fire_armour_candidate

package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func fireArmourFixture(t *testing.T, e *Engine, account string) *storage.Role {
	t.Helper()
	r := &storage.Role{ID: time.Now().UnixNano()%1000000000 + 1000, Account: account, Attributes: map[string]any{}, State: map[string]int64{}}
	r.Set(Key(2004, 5103), 1)
	r.Set(Key(2004, 6144), 1)
	for _, treasure := range e.Config.Tables["Treasure"] {
		giant := treasure.N("giant")
		if giant <= 0 {
			continue
		}
		for _, special := range e.Config.Tables["TreasureEffectItem"] {
			if special.N("giantId") != giant {
				continue
			}
			r.Set(Key(1022, giant), 1)
			r.Set(Key(1024, 1), giant)
			r.Set(Key(40022, giant), 1)
			s := treasureState{Items: map[int64]TreasureInfo{1: {ID: 1, Tid: treasure.N("tid"), GiantID: giant, SpecialEffectMap: map[int64]TreasureSpecial{1: {SpecialEffectID: special.N("tid")}}}}}
			if err := writePrivate(r, TreasureKey, s); err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	t.Fatal("no original matching treasure fixture")
	return nil
}

func TestFireArmourResonanceActualMatchingAndDynamicEffects(t *testing.T) {
	e := ployTestEngine(t)
	r := fireArmourFixture(t, e, "fire-armour")
	for _, kind := range []int64{326, 327} {
		v, err := e.Value(r, []any{kind, []any{int64(1)}})
		if err != nil || v != 1 {
			t.Fatal("native matching condition", kind, v, err)
		}
	}
	for _, op := range []string{"giantLevelUp", "effectLevelUp"} {
		if _, err := e.FireArmourResonance(r, op); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 3166) != 1 || Get(r, 4166) != 1 || Get(r, 7166) != 1 || Get(r, 8166) != 1 {
		t.Fatal("unlocked/current levels missing")
	}
	team := battle.Team{}
	if err := e.FireArmourTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if team.Bonuses[103] != 50 || team.Bonuses[104] != 50 || team.Bonuses[111] != 10 || team.Bonuses[112] != 10 {
		t.Fatal("actual battle effects missing", team.Bonuses)
	}
	before, _ := json.Marshal(r)
	if _, err := e.FireArmourResonance(r, "giantLevelUp"); !IsRefusal(err) {
		t.Fatal("unearned next level")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed state")
	}
	r.Set(Key(1024, 1), 0)
	if err := e.FireArmourRefresh(r); err != nil {
		t.Fatal(err)
	}
	team = battle.Team{}
	if err := e.FireArmourTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3166) != 1 || Get(r, 7166) != 0 || len(team.Bonuses) != 0 {
		t.Fatal("inactive formation retained bonus", team.Bonuses)
	}
}

func TestFireArmourResonanceConcurrentRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("fire-armour-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return fireArmourFixture(t, e, account) }
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("resonance rollback")
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.FireArmourResonance(r, "giantLevelUp"); err != nil {
			return err
		}
		return injected
	}); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil || Get(r, 3166) != 0 {
		t.Fatal("rollback leaked", err)
	}
	for _, op := range []string{"giantLevelUp", "effectLevelUp"} {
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
				_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.FireArmourResonance(r, op); return err })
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
			t.Fatal("duplicate unlock", op, success)
		}
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, 3166) != 1 || Get(r, 4166) != 1 {
		t.Fatal("reopen lost progression", err)
	}
}
