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

func TestJoyLifeCivilDisplayDurability(t *testing.T) {
	cfg, er := gameconfig.Load("../gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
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
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	name := fmt.Sprintf("civil-display-%d", time.Now().UnixNano())
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: time.Now().UnixMilli(), Account: name, Attributes: map[string]any{"1061": int64(1)}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	makers := map[string]func() *storage.Role{name: makeRole}
	call := func(st *storage.Store, op string) (any, error) {
		var out any
		_, err := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.JoyLifeCivilizationCommand(rs[name], op, 816)
			return err
		})
		return out, err
	}
	if _, er = call(a, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	if _, er = call(a, "startMeditate"); er != nil {
		t.Fatal(er)
	}
	before, er := a.LoadOrCreate(name, makeRole)
	if er != nil {
		t.Fatal(er)
	}
	state := func(r *storage.Role) string {
		p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
		if err != nil {
			t.Fatal(err)
		}
		v, _ := json.Marshal(p)
		return string(v)
	}
	saved := state(before)
	energy := Get(before, Key(13005, joyCivilEnergyItem))
	now = time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC)
	if _, er = call(a, "startMeditate"); !IsRefusal(er) {
		t.Fatal("display write allowed", er)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			out, err := call(st, "getUserDataForEnterActivity")
			if err == nil {
				u := out.(map[string]any)["userData"].(map[string]any)
				if gameconfig.Number(u["sectId"]) < 101 || gameconfig.Number(u["practiceVal"]) != 0 {
					err = fmt.Errorf("snapshot changed %+v", u)
				}
			}
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	after, er := a.LoadOrCreate(name, makeRole)
	if er != nil || state(after) != saved || Get(after, Key(13005, joyCivilEnergyItem)) != energy {
		t.Fatal("display created progress/energy", er)
	}
	abort := errors.New("rollback display")
	_, er = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, err := e.JoyLifeCivilizationCommand(rs[name], "getUserDataForEnterActivity", 816); err != nil {
			return err
		}
		rs[name].Set(16180, 999)
		return abort
	})
	if !errors.Is(er, abort) {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	after, er = c.LoadOrCreate(name, makeRole)
	if er != nil || Get(after, 16180) != 816 || state(after) != saved {
		t.Fatal("rollback/reopen changed snapshot", er)
	}
	fresh := makeRole()
	fresh.ID++
	fresh.Account += "-new"
	if _, err := e.JoyLifeCivilizationCommand(fresh, "getUserDataForEnterActivity", 816); !IsRefusal(err) {
		t.Fatal("new display participation", err)
	}
	// Cross-week a display request must not expose a previous week's state.
	now = now.Add(7 * 24 * time.Hour)
	if _, err := call(a, "getUserDataForEnterActivity"); !IsRefusal(err) {
		t.Fatal("stale week reused", err)
	}
	t.Log("dualStore twelve concurrent snapshot reads, no energy/practice grant, refusal, rollback, reopen and stale/absent participation passed")
}
