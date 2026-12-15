package gameplay

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeStateFailureConsumesAndPersists(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	var s *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		s, err = storage.OpenConfig(config)
	} else {
		s, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := e.joyLifePractice(&storage.Role{})
	if err != nil {
		t.Fatal(err)
	}
	var power int64
	found := false
	for _, row := range cfg.Tables["JoylifeEquipment"] {
		if row.N("activity_type") != 220 {
			continue
		}
		for lv := int64(1); lv < 20; lv++ {
			p.Forge = &JoyLifeForge{Level: 1, Equipped: map[int64]*JoyLifeEquipment{row.N("type"): {EquipmentID: row.N("id"), BaseLv: lv, AttrAdvanceList: []any{}}}}
			_, power = e.joyLifeProperty(p)
			if power > 2000 && power < 8000 {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no original equipment in partial success range")
	}
	rate := (power - 2000) * 1000 / 6000
	account := ""
	prefix := fmt.Sprintf("joy-state-failure-%d", time.Now().UnixNano())
	for i := 0; i < 10000; i++ {
		candidate := fmt.Sprintf("%s-%d", prefix, i)
		h := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/1001/1", candidate, p.Period)))
		if int64(binary.LittleEndian.Uint64(h[:8])%1000) >= rate {
			account = candidate
			break
		}
	}
	if account == "" {
		t.Fatal("cannot construct deterministic failure fixture")
	}
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: 45, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	// Exact-cap fixture isolates failed-attempt accounting; the other test earns practice naturally.
	p.Practice = 41000
	_, err = s.Transaction(account, makeRole, func(r *storage.Role) error { return writePrivate(r, joyLifeStateKey, p) })
	if err != nil {
		t.Fatal(err)
	}
	var out any
	_, err = s.Transaction(account, makeRole, func(r *storage.Role) error { var er error; out, er = e.JoyLifeStateUpgrade(r, 814); return er })
	if err != nil {
		t.Fatal(err)
	}
	data := out.(map[string]any)
	if data["result"] != false || data["stateId"] != int64(1001) || data["practiceVal"] != int64(32800) || data["subPracticeVal"] != int64(8200) {
		t.Fatal(data)
	}
	r, err := s.LoadOrCreate(account, makeRole)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := e.joyLifePractice(r)
	if err != nil || saved.LastBreakFailMS != now.UnixMilli() || saved.Practice != 32800 {
		t.Fatal(saved, err)
	}
}

func TestJoyLifeStateRealPracticeConcurrentPromotion(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, er = storage.OpenConfig(file)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	account := fmt.Sprintf("joy-state-%d", time.Now().UnixNano())
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: 44, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	tx := func(fn func(*storage.Role) error) error { _, er := a.Transaction(account, makeRole, fn); return er }
	call := func(s *storage.Store, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, makeRole, func(r *storage.Role) error {
			var inner error
			out, inner = e.JoyLifeStateUpgrade(r, 814)
			if inner == nil && abort {
				return errors.New("rollback")
			}
			return inner
		})
		return out, er
	}
	if _, err = call(a, false); !IsRefusal(err) {
		t.Fatal("empty practice allowed", err)
	}
	// Original equipment fixture only; practice is earned through elapsed meditation.
	err = tx(func(r *storage.Role) error {
		_, er := e.JoyLifePracticeCommand(r, "startMeditate", 814)
		if er != nil {
			return er
		}
		p, er := e.joyLifePractice(r)
		if er != nil {
			return er
		}
		f := joyLifeForge(p)
		for _, row := range cfg.Tables["JoylifeEquipment"] {
			if row.N("activity_type") == 220 && row.N("quality") == 5 {
				f.Equipped[row.N("type")] = &JoyLifeEquipment{EquipmentID: row.N("id"), BaseLv: 300, AttrAdvanceList: []any{}}
			}
		}
		return writePrivate(r, joyLifeStateKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(410 * time.Minute)
	if _, err = call(a, true); err == nil || err.Error() != "rollback" {
		t.Fatal("successful upgrade rollback missing", err)
	}
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 != 0 && os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
			s = b
		}
		go func(s *storage.Store) { _, er := call(s, false); results <- er }(s)
	}
	wins := 0
	for i := 0; i < 12; i++ {
		er := <-results
		if er == nil {
			wins++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if wins != 1 {
		t.Fatalf("commits=%d", wins)
	}
	r, err := b.LoadOrCreate(account, makeRole)
	if err != nil {
		t.Fatal(err)
	}
	// File Store keeps an in-process cache, so reopen rather than read another cached instance.
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" {
		c := open()
		defer c.Close()
		r, err = c.LoadOrCreate(account, makeRole)
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := e.joyLifePractice(r)
	if err != nil || p.StateID != 2001 || p.Practice != 0 {
		t.Fatalf("first upgrade %+v %v", p, err)
	}
	now = now.Add(1441 * time.Minute)
	out, err := call(a, false)
	if err != nil || out.(map[string]any)["stateId"] != int64(2002) {
		t.Fatal(out, err)
	}
	now = now.Add(1659 * time.Minute)
	if _, err = call(a, false); !IsRefusal(err) {
		t.Fatal("missing promotion tasks accepted", err)
	}
	// Satisfy configured promotion requirements through actual event endpoints.
	for _, mission := range []int64{10002, 10003} {
		err = tx(func(r *storage.Role) error {
			_, er := e.JoyLifePVECommand(r, "missionEnterFloor", 814, mission, 0, 0)
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = tx(func(r *storage.Role) error {
		_, er := e.JoyLifeEventCommand(r, "eventAwardGet", 814, 10002, 6, 1, 0)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	err = tx(func(r *storage.Role) error {
		_, er := e.JoyLifeEventCommand(r, "eventAwardGet", 814, 10003, 8, 1, 0)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err = call(a, false)
	if err != nil || out.(map[string]any)["stateId"] != int64(3001) {
		t.Fatal(out, err)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, makeRole)
	if err != nil {
		t.Fatal(err)
	}
	p, err = e.joyLifePractice(r)
	if err != nil || p.StateID != 3001 || p.Practice != 0 {
		t.Fatalf("reopen %+v %v", p, err)
	}
}
