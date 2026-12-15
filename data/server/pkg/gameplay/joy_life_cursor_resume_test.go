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

func TestJoyLifeCursorResumeDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("joy-act-ui-%d", time.Now().UnixNano())
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: 1234, Account: acc, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	call := func(s *storage.Store, id, v int64, abort bool) error {
		_, er := s.Transaction(acc, makeRole, func(r *storage.Role) error {
			if er := e.JoyLifeUISetting(r, id, v); er != nil {
				return er
			}
			if abort {
				return errors.New("forced")
			}
			return nil
		})
		return er
	}

	if er := call(a, 22180, 1, false); !IsRefusal(er) {
		t.Fatal("no mission", er)
	}
	if er := call(a, 22180, 9, false); !IsRefusal(er) {
		t.Fatal("outside x", er)
	}
	if er := call(a, 23180, 5, false); !IsRefusal(er) {
		t.Fatal("outside y", er)
	}
	if er := call(a, 122180, 1, false); !IsRefusal(er) {
		t.Fatal("forged tid", er)
	}
	if er := call(a, 22180, 0, false); er != nil {
		t.Fatal("pre-entry reset", er)
	}
	_, err = a.Transaction(acc, makeRole, func(r *storage.Role) error {
		_, er := e.JoyLifePVECommand(r, "missionEnterFloor", 814, 10001, 0, 0)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Transaction(acc, makeRole, func(r *storage.Role) error {
		p, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if er != nil {
			return er
		}
		p.PVE.CurrentMission = 0
		return writePrivate(r, joyLifeStateKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := call(a, 22180, 1, true); er == nil || IsRefusal(er) {
		t.Fatal(er)
	}
	r, _ := a.LoadOrCreate(acc, makeRole)
	if Get(r, 22180) != 0 {
		t.Fatal("rollback leaked")
	}
	rolled, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
	if er != nil || rolled.PVE.CurrentMission != 0 {
		t.Fatal("restore rollback leaked", er)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- call(s, 22180, 1, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	if er := call(a, 23180, 1, false); er != nil {
		t.Fatal(er)
	}
	z := open()
	defer z.Close()
	r, err = z.LoadOrCreate(acc, makeRole)
	if err != nil || Get(r, 22180) != 1 || Get(r, 23180) != 1 {
		t.Fatal("reopen", err)
	}
	p, err := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
	if err != nil || p.PVE.CurrentMission != 10001 || len(p.PVE.Missions[10001].Grids) != 0 || p.PVE.Battle != nil {
		t.Fatal("cursor altered gameplay", err)
	}
	_, err = z.Transaction(acc, makeRole, func(r *storage.Role) error {
		if _, er := e.JoyLifePVECommand(r, "missionEnterFloor", 814, 10002, 0, 0); er != nil {
			return er
		}
		p, er := readPrivate[*JoyLifePractice](r, joyLifeStateKey)
		if er != nil {
			return er
		}
		p.PVE.CurrentMission = 0
		return writePrivate(r, joyLifeStateKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := call(z, 22180, 2, false); er != nil {
		t.Fatal("multiple real entered maps", er)
	}
	r, _ = z.LoadOrCreate(acc, makeRole)
	p, _ = readPrivate[*JoyLifePractice](r, joyLifeStateKey)
	if p.PVE.CurrentMission != 0 {
		t.Fatal("invented ambiguous selection")
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := call(z, 22180, 2, false); !IsRefusal(er) {
		t.Fatal("old period", er)
	}
}
