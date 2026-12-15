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

func TestJoyLifeSkyPVEConcurrencyRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("joy-sky-pve-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5150), true)
		r.Set(1061, 1)
		return r
	}
	forced := errors.New("forced rollback")
	call := func(s *storage.Store, op string, x, opt int64, abort bool) (any, error) {
		var out any
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var er error
			if op == "exploreGrid" {
				out, er = e.JoyLifeCivilizationExplore(r, 817, 10001, x, 0)
			} else {
				out, er = e.JoyLifeCivilizationEvent(r, op, 817, 10001, x, 0, opt)
			}
			if er == nil && abort {
				return forced
			}
			return er
		})
		return out, er
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		if _, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817); er != nil {
			return er
		}
		_, er := e.JoyLifeCivilizationMapCommand(r, "missionEnterFloor", 817, 10001)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "eventAwardGet", 2, 0, false); !IsRefusal(err) {
		t.Fatal("no victory", err)
	}
	if _, err = call(a, "exploreGrid", 4, 0, false); !IsRefusal(err) {
		t.Fatal("skip order", err)
	}
	if _, err = call(a, "exploreGrid", 2, 0, true); !errors.Is(err, forced) {
		t.Fatal(err)
	}
	first, err := call(a, "exploreGrid", 2, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	fight := first.(map[string]any)
	frames := fight["battleResultList"].([]JoyLifeFrame)
	for _, frame := range frames {
		if frame.Time != frame.Num*2000 {
			t.Fatal("274 requires elapsed milliseconds", frame)
		}
	}
	// Replay an actual persisted absolute timeline through another Store. The
	// projection must not convert stored deadlines or charge another energy.
	_, err = b.Transaction(account, maker, func(r *storage.Role) error {
		_, v, er := e.joyCivilAdventureContext(r, 817)
		if er != nil {
			return er
		}
		for _, frame := range v.Battle.Frames {
			if frame.Time != v.Battle.Started+frame.Num*2000 {
				t.Fatal("persisted absolute timeline changed", frame)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var replayWG sync.WaitGroup
	for i := 0; i < 12; i++ {
		replayWG.Add(1)
		go func(i int) {
			defer replayWG.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			out, er := call(s, "exploreGrid", 2, 0, false)
			if er != nil {
				t.Error(er)
				return
			}
			for _, frame := range out.(map[string]any)["battleResultList"].([]JoyLifeFrame) {
				if frame.Time != frame.Num*2000 {
					t.Error("legacy replay absolute", frame)
				}
			}
		}(i)
	}
	replayWG.Wait()
	reopened := open()
	defer reopened.Close()
	legacy, er := call(reopened, "exploreGrid", 2, 0, false)
	if er != nil {
		t.Fatal(er)
	}
	for _, frame := range legacy.(map[string]any)["battleResultList"].([]JoyLifeFrame) {
		if frame.Time != frame.Num*2000 {
			t.Fatal("reopened legacy timeline", frame)
		}
	}
	if frames[len(frames)-1].Winner != 1 || len(fight["missionInfo"].(*JoyLifeMission).Grids) != 0 {
		t.Fatal("actual first victory must not mark completed", frames)
	}
	if _, err = call(a, "exploreGrid", 2, 0, false); err != nil {
		t.Fatal("replay", err)
	}
	_, err = a.Transaction(account, maker, func(r *storage.Role) error {
		if Get(r, Key(13005, 177109)) != 29 {
			t.Fatal("retry double energy", Get(r, Key(13005, 177109)))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "eventAwardGet", 2, 0, true); !errors.Is(err, forced) {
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
			_, er := call(s, "eventAwardGet", 2, 0, false)
			results <- er
		}(i)
	}
	wg.Wait()
	close(results)
	n := 0
	for er := range results {
		if er == nil {
			n++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if n != 1 {
		t.Fatal("claim commits", n)
	}
	c := open()
	defer c.Close()
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, v, er := e.joyCivilAdventureContext(r, 817)
		if er != nil {
			return er
		}
		if len(p.Missions[10001].Grids) != 1 || !v.Battle.Claimed || v.Items[3001] != 2 {
			t.Fatal("reopen", v, p.Missions)
		}
		if Get(r, Key(13005, 177111)) != 1 {
			t.Fatal("reward once")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "eventAwardGet", 3, 3, false); !IsRefusal(err) {
		t.Fatal("invalid choice", err)
	}
	if _, err = call(c, "eventAwardGet", 3, 1, false); err != nil {
		t.Fatal(err)
	}
	// Advance only test state to each chest boundary; no full-map victory claim.
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, _, er := e.joyCivilAdventureContext(r, 817)
		if er != nil {
			return er
		}
		terrain, er := e.joyCivilTerrain(p, 10001)
		if er != nil {
			return er
		}
		for _, g := range terrain {
			if g.X >= 4 && g.X < 8 {
				g.FinishStatus = 2
				p.Missions[10001].Grids = append(p.Missions[10001].Grids, g)
			}
		}
		return writePrivate(r, joyCivilKey(817), p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "eventAwardGet", 8, 0, false); err != nil {
		t.Fatal("501", err)
	}
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyCivilState(r, 817, false)
		if er != nil {
			return er
		}
		en, er := e.joyCivilEnergy(r, p)
		if er != nil {
			return er
		}
		if en.Luck != 5 {
			t.Fatal("real luck", en.Luck)
		}
		if _, er = e.JoyLifeCivilizationEquipmentCommand(r, "tripodDraw", 817, 0); er != nil {
			return er
		}
		en, er = e.joyCivilEnergy(r, p)
		if er != nil || en.Luck != 4 || Get(r, Key(13005, 177107)) != 4 || Get(r, Key(13005, 173108)) != 0 {
			t.Fatal("earned 274 material must debit with draw", en, er)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "exploreGrid", 22, 0, false); !IsRefusal(err) {
		t.Fatal("premature finish", err)
	}
	// Controlled completion boundary fixture, not a claim of beating every NPC.
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		p, er := e.joyCivilState(r, 817, false)
		if er != nil {
			return er
		}
		terrain, er := e.joyCivilTerrain(p, 10001)
		if er != nil {
			return er
		}
		p.Missions[10001].Grids = []*JoyLifeGrid{}
		for _, g := range terrain {
			if g.EventID != 1000 && g.EventID != 2000 {
				g.FinishStatus = 2
				p.Missions[10001].Grids = append(p.Missions[10001].Grids, g)
			}
		}
		return writePrivate(r, joyCivilKey(817), p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "exploreGrid", 22, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "subsectionGet", 0, 1, true); !errors.Is(err, forced) {
		t.Fatal("completion rollback", err)
	}
	if _, err = call(c, "subsectionGet", 0, 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(c, "subsectionGet", 0, 1, false); !IsRefusal(err) {
		t.Fatal("duplicate completion", err)
	}
}
