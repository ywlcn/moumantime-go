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

func TestJoyLifeCivilizationMapConcurrencyRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("joy-civil-map-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		r.Set(1061, 1)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, mission int64, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifeCivilizationMapCommand(r, op, 816, mission)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, er
	}
	if _, err = call(a, "missionEnterFloor", 10001, false); !IsRefusal(err) {
		t.Fatal("unentered", err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "missionEnterFloor", 10002, false); !IsRefusal(err) {
		t.Fatal("cross-type skip", err)
	}
	if _, err = call(a, "missionEnterFloor", 10001, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := call(s, "missionEnterFloor", 10001, false)
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for er := range results {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatal("commits", success)
	}
	c := open()
	defer c.Close()
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyCivilState(r, 816, false)
		if er != nil {
			return er
		}
		v, er := readPrivate[*joyCivilMapState](r, joyCivilMapKey(816))
		if er != nil {
			return er
		}
		if v.CurrentMission != 10001 || len(p.Missions) != 1 || p.Missions[10001].Finish || len(p.Missions[10001].Grids) != 0 {
			t.Fatal("reopen", v, p.Missions)
		}
		terrain, er := e.joyCivilTerrain(p, 10001)
		if er != nil {
			return er
		}
		if len(terrain) != 22 || terrain[21].X != 22 || terrain[21].Y != 0 || terrain[1].EventID != 110109 {
			t.Fatal(terrain)
		}
		if er = e.JoyLifeCursorSetting(r, 22180, 22); er != nil {
			return er
		}
		if er = e.JoyLifeCursorSetting(r, 23180, 0); er != nil {
			return er
		}
		if !IsRefusal(e.JoyLifeCursorSetting(r, 22180, 23)) || !IsRefusal(e.JoyLifeCursorSetting(r, 23180, 1)) {
			t.Fatal("cursor bounds")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "enterPracticeMenu", 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "leavePracticeMenu", 0, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	if _, err = call(c, "leavePracticeMenu", 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "leavePracticeMenu", 0, false); !IsRefusal(err) {
		t.Fatal(err)
	}
	// A legitimately completed first map, owned by the single authoritative record,
	// allows global successor 10002 although its config type changes from 2 to 3.
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyCivilState(r, 816, false)
		if er != nil {
			return er
		}
		p.Missions[10001].Finish = true
		return writePrivate(r, joyCivilKey(816), p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "missionEnterFloor", 10002, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(c, "missionEnterFloor", 10001, false); !IsRefusal(err) {
		t.Fatal("new period old context", err)
	}
}
