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

func TestJoyLifeEventClaimConcurrentRollback(t *testing.T) {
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
	account := fmt.Sprintf("joy-event-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 123, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, mission, x, y int64, abort bool) (any, error) {
		var out any
		_, err := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifePVECommand(r, op, 814, mission, x, y)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, err
	}
	if _, err = call(a, "missionEnterFloor", 10001, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	claim := func(s *storage.Store, op string, x, y, option int64, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			out, er = e.JoyLifeEventCommand(r, op, 814, 10001, x, y, option)
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, er
	}
	if _, err = claim(a, "eventAwardGet", 1, 3, 0, false); !IsRefusal(err) {
		t.Fatal("unearned task", err)
	}
	if _, err = claim(a, "eventAwardGet", 1, 4, 0, false); !IsRefusal(err) {
		t.Fatal("underpowered battle skip", err)
	}
	if _, err = claim(a, "eventAwardGet", 0, 4, 0, true); !errors.Is(err, forced) {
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
			_, er := claim(s, "eventAwardGet", 0, 4, 0, false)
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
		t.Fatalf("claim wins=%d", wins)
	}
	if _, err = claim(a, "eventAwardAutoGet", 1, 1, 3, false); !IsRefusal(err) {
		t.Fatal("invalid option", err)
	}
	if _, err = claim(a, "eventAwardAutoGet", 1, 1, 2, false); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	if _, err = claim(c, "eventAwardGet", 0, 4, 0, false); !IsRefusal(err) {
		t.Fatal("reopen duplicate", err)
	}
	r, err := a.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.joyLifePractice(r)
	if err != nil {
		t.Fatal(err)
	}
	m := p.PVE.Missions[10001]
	if len(m.Grids) != 2 || m.Grids[0].FinishStatus != 2 || Get(r, Key(13005, 110022)) != 30 || Get(r, Key(13005, 110124)) != 4 {
		t.Fatalf("wrong true rewards %v %v", m, r.Attributes)
	}
	if _, err = claim(a, "subsectionGet", 0, 0, 1, false); !IsRefusal(err) {
		t.Fatal("incomplete mission paid", err)
	}
	// Power boundary fixture only: equipment production itself is tested through
	// energyUse/draw/replace. Use actual table gear and levels, never seed wins.
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyLifePractice(r)
		if er != nil {
			return er
		}
		f := joyLifeForge(p)
		f.Level = 70
		for _, row := range cfg.Tables["JoylifeState"] {
			if row.N("activity_type") == 220 && row.N("attributeAdd") > e.joyLifeStateRow(p.StateID).N("attributeAdd") {
				p.StateID = row.N("id")
			}
		}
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
	terrain, err := e.joyLifeTerrain(10001)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range terrain {
		row := e.joyLifeConfig("JoylifeMissionEvent", "id", g.EventID)
		if row == nil || row.N("type") == 401 || row.N("type") == 402 || (g.X == 0 && g.Y == 4) || (g.X == 1 && g.Y == 1) {
			continue
		}
		opt := int64(0)
		if row.N("type") == 200 {
			opt = 1
		}
		if _, err = claim(a, "eventAwardGet", g.X, g.Y, opt, false); err != nil {
			t.Fatalf("event %d %v", g.EventID, err)
		}
	}
	for _, g := range terrain {
		row := e.joyLifeConfig("JoylifeMissionEvent", "id", g.EventID)
		if row != nil && (row.N("type") == 401 || row.N("type") == 402) {
			if _, err = claim(a, "eventAwardGet", g.X, g.Y, 0, false); err != nil {
				t.Fatalf("earned task %d %v", g.EventID, err)
			}
		}
	}
	if _, err = call(a, "exploreGrid", 10001, 8, 3, false); err != nil {
		t.Fatal(err)
	}
	if _, err = claim(a, "subsectionGet", 0, 0, 1, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	if _, err = claim(a, "subsectionGet", 0, 0, 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err = claim(c, "subsectionGet", 0, 0, 1, false); !IsRefusal(err) {
		t.Fatal("completion repeated", err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyLifePractice(r)
		if er != nil {
			return er
		}
		m := p.PVE.Missions[10001]
		if !m.Finish || len(m.Subsections) != 1 || len(m.Grids) != len(terrain)-2 {
			t.Fatalf("bad completed state %+v", m)
		}
		if Get(r, Key(13005, 112088)) != 1 {
			t.Fatal("actual completion award missing")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
