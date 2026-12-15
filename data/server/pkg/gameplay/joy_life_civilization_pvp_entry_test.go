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

func TestJoyLifeCivilPVPEntryDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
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
	prefix := fmt.Sprintf("joy-pvp-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + 4*i
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1), "7001": "治理修士"}}
			r.Set(Key(2004, 5150), true)
			r.Set(Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 10000)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": 816}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, n, op string) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, er = e.JoyLifeCivilPVPEntryCommand(rs[world], rs[n], rs, op, gameconfig.Row{"activityId": 816})
			return er
		})
		return out, er
	}
	if _, err = call(a, names[0], "getPlaceInfo"); !IsRefusal(err) {
		t.Fatal("map before entry", err)
	}
	info, err := call(a, names[0], "getPvpInfo")
	if err != nil {
		t.Fatal(err)
	}
	clock := info.(map[string]any)
	if clock["status"] != int64(2) || gameconfig.Number(clock["endTime"])-gameconfig.Number(clock["startTime"]) != 86100000 {
		t.Fatal(clock)
	}
	rollback := errors.New("rollback pvp join")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, er := e.JoyLifeCivilPVPEntryCommand(rs[world], rs[names[0]], rs, "enterPvp", gameconfig.Row{"activityId": 816})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	w, err := a.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	book, err := e.joyCivilPVPBook(w, 1)
	if err != nil || len(book.Rounds) != 0 {
		t.Fatal("rollback leaked", book, err)
	}
	var wg sync.WaitGroup
	fail := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := call(s, names[i%len(names)], "enterPvp")
			fail <- er
		}(i)
	}
	wg.Wait()
	close(fail)
	for er := range fail {
		if er != nil {
			t.Fatal(er)
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.joyCivilPVPBook(rs[world], 1)
		if er != nil {
			return er
		}
		round, _, _, _ := e.joyCivilPVPClock()
		if len(v.Rounds[round].Members) != 4 {
			return fmt.Errorf("duplicate members: %d", len(v.Rounds[round].Members))
		}
		m := v.Rounds[round].Members[base]
		m.Property["hp"] = int64(1)
		return writePrivate(rs[world], joyCivilPVPKey(1), v)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[0], "leavePvp"); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[0], "leavePvp"); !IsRefusal(err) {
		t.Fatal("double leave", err)
	}
	c := open()
	defer c.Close()
	out, err := call(c, names[0], "enterPvp")
	if err != nil {
		t.Fatal(err)
	}
	u := out.(map[string]any)["pvpUserData"].(map[string]any)
	if gameconfig.Number(u["property"].(map[string]any)["hp"]) != 1 {
		t.Fatal("reenter healed", u)
	}
	mapView, err := call(c, names[0], "getPlaceInfo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mapView.(map[string]any)["placeList"].([]any)) != 18 {
		t.Fatal(mapView)
	}
	now = now.Add(24 * time.Hour)
	if _, err = call(c, names[0], "getPlaceInfo"); !IsRefusal(err) {
		t.Fatal("previous round presence", err)
	}
	out, err = call(c, names[0], "enterPvp")
	if err != nil {
		t.Fatal(err)
	}
	if gameconfig.Number(out.(map[string]any)["pvpUserData"].(map[string]any)["property"].(map[string]any)["hp"]) <= 1 {
		t.Fatal("new round snapshot", out)
	}
	_, day, _, _ := e.joyCivilPVPClock()
	now = time.Unix(day+100, 0)
	if _, err = call(c, names[0], "enterPvp"); err != nil {
		t.Fatal("prepare entry", err)
	}
	now = now.Add(8 * 24 * time.Hour)
	if _, err = call(c, names[0], "enterPvp"); !IsRefusal(err) {
		t.Fatal("old week entry", err)
	}
}
