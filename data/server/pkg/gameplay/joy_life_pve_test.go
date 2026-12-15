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

func TestJoyLifePVEDiscoveryConcurrentRollbackReopen(t *testing.T) {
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
	account := fmt.Sprintf("joy-pve-%d", time.Now().UnixNano())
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
	for _, op := range []string{"enterPracticeMenu", "leavePracticeMenu", "enterPracticeMenu"} {
		if _, err = call(a, op, 0, 0, 0, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = call(a, "missionEnterFloor", 10004, 0, 0, false); !IsRefusal(err) {
		t.Fatal("locked mission", err)
	}
	if _, err = call(a, "missionEnterFloor", 10001, 0, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "exploreGrid", 10001, 8, 3, false); !IsRefusal(err) {
		t.Fatal("unfinished exit accepted", err)
	}
	if _, err = call(a, "exploreGrid", 10001, 1, 4, false); err != nil {
		t.Fatal("ordinary battle failed to start", err)
	}
	if _, err = call(a, "exploreGrid", 10001, 1, 3, true); !errors.Is(err, forced) {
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
			_, er := call(s, "exploreGrid", 10001, 1, 3, false)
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
		t.Fatalf("discovery wins=%d", wins)
	}
	c := open()
	defer c.Close()
	if _, err = call(c, "exploreGrid", 10001, 1, 3, false); !IsRefusal(err) {
		t.Fatal("duplicate discovery", err)
	}
	_, err = c.Transaction(account, maker, func(r *storage.Role) error {
		out, er := e.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		if er != nil {
			return er
		}
		list := out.(map[string]any)["userData"].(map[string]any)["missionInfoList"].([]any)
		if len(list) != 1 {
			t.Fatal(list)
		}
		m := list[0].(*JoyLifeMission)
		if m.Finish || len(m.Grids) != 1 || m.Grids[0].FinishStatus != 1 || m.Grids[0].EventID != 140201 {
			t.Fatalf("wrong persisted discovery %+v", m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
