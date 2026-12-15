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

func TestJoyLifeSkyStateDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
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
	account := fmt.Sprintf("sky-state-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 800123, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 5150), true)
		return r
	}
	command := func(id int64, op string) error {
		_, er := a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.JoyLifeCivilizationCommand(r, op, id); return er })
		return er
	}
	upgrade := func(s *storage.Store, id int64, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			_, er := e.JoyLifeSkyRepairUpgrade(r, id)
			if er == nil && abort {
				return errors.New("forced rollback")
			}
			return er
		})
		return er
	}
	if er := upgrade(a, 817, false); !IsRefusal(er) {
		t.Fatal("no participation", er)
	}
	if er := command(817, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	if er := upgrade(a, 817, false); !IsRefusal(er) {
		t.Fatal("population insufficient", er)
	}
	if er := command(817, "startMeditate"); er != nil {
		t.Fatal(er)
	}
	now = now.Add(410 * time.Minute)
	if er := upgrade(a, 816, false); !IsRefusal(er) {
		t.Fatal("wrong activity", er)
	}
	if er := upgrade(a, 817, true); er == nil || IsRefusal(er) {
		t.Fatal("rollback", er)
	}
	r, _ := a.LoadOrCreate(account, maker)
	p, _ := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if p.StateID != 1001 || p.Practice != 0 {
		t.Fatal("rollback leaked", p)
	}
	ch := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			ch <- upgrade(s, 817, false)
		}(i)
	}
	wg.Wait()
	close(ch)
	n := 0
	for er := range ch {
		if er == nil {
			n++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if n != 1 {
		t.Fatal("success count", n)
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, _ = readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	if p.StateID != 2001 || p.Practice != 0 || len(p.Buildings) != 0 {
		t.Fatal("persisted transition", p)
	}
	if q, _ := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816)); q != nil {
		t.Fatal("cross activity state")
	}
	// Verified 274 profession table: id301 +300 per mille, no save-world buildings.
	p.MountID = 301
	p.Buildings[1] = true
	if got := e.joyCivilSpeed(p); got != 260 {
		t.Fatal("profession rate", got)
	}
	p.StateID = 2002
	p.Practice = 499000
	p.LastUpgradeMS = 0
	p.Meditating = false
	p.MountID = 0
	_, err = a.Transaction(account, maker, func(r *storage.Role) error { return writePrivate(r, joyCivilKey(817), p) })
	if err != nil {
		t.Fatal(err)
	}
	if er := upgrade(a, 817, false); !IsRefusal(er) {
		t.Fatal("missing mission or power must refuse", er)
	}
	if er := command(816, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	if er := upgrade(a, 817, false); !IsRefusal(er) {
		t.Fatal("selected other activity", er)
	}
	if er := command(817, "getUserDataForEnterActivity"); er != nil {
		t.Fatal(er)
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	if er := upgrade(a, 817, false); !IsRefusal(er) {
		t.Fatal("ended", er)
	}
}
