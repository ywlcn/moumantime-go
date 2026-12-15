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

func TestJoyLifeCivilStateSyncIsolationAndBuildings(t *testing.T) {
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
	account := fmt.Sprintf("joy-civil-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	command := func(id int64, op string) error {
		_, er := a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.JoyLifeCivilizationCommand(r, op, id); return er })
		return er
	}
	build := func(s *storage.Store, id int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, er := e.JoyLifeCivilizationBuild(r, id)
			if er == nil && abort {
				return errors.New("forced")
			}
			return er
		})
		return er
	}
	if er := build(a, 1, false); !IsRefusal(er) {
		t.Fatal("not entered", er)
	}
	if er := command(814, "getUserDataForEnterActivity"); !IsRefusal(er) {
		t.Fatal("wrong game", er)
	}
	if er := command(816, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	if er := command(816, "leaveSecondMenu"); !IsRefusal(er) {
		t.Fatal("not in menu", er)
	}
	if er := command(816, "enterSecondMenu"); er != nil {
		t.Fatal(er)
	}
	if er := command(816, "leaveSecondMenu"); er != nil {
		t.Fatal(er)
	}
	if er := build(a, 2, false); !IsRefusal(er) {
		t.Fatal("wrong building state", er)
	}
	if er := build(a, 1, true); er == nil || IsRefusal(er) {
		t.Fatal("forced rollback", er)
	}
	r, _ := a.LoadOrCreate(account, maker)
	if Get(r, Key(26180, 1)) != 0 {
		t.Fatal("unlock leaked")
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
			results <- build(s, 1, false)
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
		t.Fatal("duplicate building", wins)
	}
	if er := command(816, "startMeditate"); er != nil {
		t.Fatal(er)
	}
	now = now.Add(2 * time.Minute)
	if er := command(816, "getChangeData"); er != nil {
		t.Fatal(er)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
	if err != nil || !p.Buildings[1] || p.Practice != 202 || Get(r, Key(26180, 1)) != 1 {
		t.Fatal("durable building/speed", p, err)
	}
	if _, ok := r.Data[joyLifeStateKey]; ok {
		t.Fatal("civilization polluted 220")
	}
	if er := command(817, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(26180, 1)) != 0 {
		t.Fatal("263 unlock leaked into274")
	}
	if er := build(a, 1, false); !IsRefusal(er) {
		t.Fatal("274 unearned practice", er)
	}
	if er := command(817, "startMeditate"); er != nil {
		t.Fatal(er)
	}
	now = now.Add(410 * time.Minute)
	if er := build(a, 1, false); !IsRefusal(er) {
		t.Fatal("274 unsupported building", er)
	}
	if er := command(817, "getChangeData"); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	again, er := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if er != nil || again.Practice != 41000 || again.Buildings[1] || e.joyCivilSpeed(again) != 100 {
		t.Fatal("274 threshold/source mismatch", er)
	}
	if er := command(816, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(26180, 1)) != 1 {
		t.Fatal("263 unlock not restored")
	}
	upgrade := func(s *storage.Store, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, er := e.JoyLifeCivilizationUpgrade(r, 816)
			if er == nil {
				before, _ := json.Marshal(r)
				v, e2 := e.JoyLifeCivilizationUserSnapshot(r)
				after, _ := json.Marshal(r)
				if e2 != nil {
					return e2
				}
				if string(before) != string(after) {
					return errors.New("snapshot mutates role")
				}
				u := v.(map[string]any)["userData"].(map[string]any)
				p := u["property"].(map[string]any)
				if fmt.Sprint(p["attack"]) != "340" || fmt.Sprint(p["hp"]) != "3400" || fmt.Sprint(u["powerVal"]) != "340" {
					return errors.New("stale full property")
				}
			}
			if er == nil && abort {
				return errors.New("forced upgrade rollback")
			}
			return er
		})
		return er
	}
	if er := upgrade(a, true); er == nil || IsRefusal(er) {
		t.Fatal("upgrade rollback", er)
	}
	results = make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			results <- upgrade(s, false)
		}(i)
	}
	wg.Wait()
	close(results)
	wins = 0
	for er := range results {
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate upgrade", wins)
	}
	r, _ = c.LoadOrCreate(account, maker)
	p, er = readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
	if er != nil || p.StateID != 2001 || e.joyCivilSpeed(p) != 202 {
		t.Fatal("upgrade durable", p, er)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		_, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := build(a, 1, false); !IsRefusal(er) {
		t.Fatal("220 context leaked", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := command(816, "getChangeData"); !IsRefusal(er) {
		t.Fatal("old period", er)
	}
}
