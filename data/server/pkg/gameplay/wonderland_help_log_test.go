package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWonderlandHelpLogDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	prefix := fmt.Sprintf("wonder-log-%d", time.Now().UnixNano())
	world, actor := prefix+"-world", prefix+"-actor"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, actor: func() *storage.Role {
		r := teamPveTestRole(t, e, 32001, actor)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 170120), 10)
		r.Set(Key(13005, 101000), 0)
		return r
	}}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(makers, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandFoundation(rs[world], rs[actor], "enterActivity", 819)
		if er != nil {
			return er
		}
		_, er = e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 15})
		if er != nil {
			return er
		}
		_, _, _, er = e.WonderlandExplore(rs[world], rs[actor], 819, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		_, er = e.WonderlandMove(rs[world], rs[actor], 819, 1, WonderlandPosition{25, 14})
		if er != nil {
			return er
		}
		for _, p := range []WonderlandPosition{{24, 14}, {26, 14}} {
			_, _, _, er = e.WonderlandExplore(rs[world], rs[actor], 819, p)
			if er != nil {
				return er
			}
		}
		_, _, er = e.WonderlandGuardian(rs[world], rs[actor], "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14})
		return er
	}))
	hit := func(rs map[string]*storage.Role) error {
		_, _, er := e.WonderlandGuardian(rs[world], rs[actor], "battleFieldOperate", 819, 1, 0, 6, WonderlandPosition{})
		return er
	}
	check := func(rs map[string]*storage.Role, hits int64) error {
		out, er := e.WonderlandHelpLog(rs[world], rs[actor], 819)
		if er != nil {
			return er
		}
		rows := out.(map[string]any)["eventData"].([]any)
		if hits == 3 {
			if len(rows) != 1 || rows[0].(map[string]any)["monster"].(map[string]any)["dead"] != true {
				return errors.New("new finder reward missing from death log")
			}
		} else {
			if len(rows) != 1 {
				return errors.New("missing active log")
			}
			mon := rows[0].(map[string]any)["monster"].(map[string]any)
			if mon["dead"] != false || mon["blood"].(int64) <= 0 {
				return errors.New("invalid live log")
			}
		}

		book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if er != nil {
			return er
		}
		g := book.Groups[fmt.Sprintf("p:%d", rs[actor].ID)]
		guard := g.Guardians[1]
		reward, energy, key := int64(2), int64(7), int64(0)
		if hits > 1 {
			energy -= hits - 1
		}
		if hits == 3 {
			reward++
			key = 1
		}
		if Get(rs[actor], Key(13005, 101000)) != reward || Get(rs[actor], Key(13005, 170120)) != energy || g.Floor.Islands[0].Keys != key {
			return errors.New("guardian economy")
		}
		if hits == 0 && guard.Damage != 0 || hits == 3 && guard.Damage != guard.HP {
			return errors.New("guardian blood")
		}
		return nil
	}
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := hit(rs); er != nil {
			return er
		}
		return errors.New("forced rollback")
	})
	if er == nil {
		t.Fatal("rollback")
	}
	must(tx(a, func(rs map[string]*storage.Role) error { return check(rs, 0) }))
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := tx(s, hit)
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	if successes.Load() != 1 {
		t.Fatal("simultaneous hit", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 1) }))
	now++
	must(tx(c, func(rs map[string]*storage.Role) error { rs[actor].Set(Key(13005, 170120), 0); return nil }))
	if er := tx(c, hit); !IsRefusal(er) {
		t.Fatal("empty energy", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error { rs[actor].Set(Key(13005, 170120), 7); return check(rs, 1) }))
	must(tx(c, hit))
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 2) }))
	now++
	must(tx(c, hit))
	must(tx(c, func(rs map[string]*storage.Role) error { return check(rs, 3) }))
	now++
	if er := tx(c, hit); !IsRefusal(er) {
		t.Fatal("duplicate kill", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, _, er := e.WonderlandGuardian(rs[world], rs[actor], "battleFieldData", 819, 0, 0, 0, WonderlandPosition{})
		if er != nil {
			return er
		}
		_, _, er = e.WonderlandGuardian(rs[world], rs[actor], "battleFieldLeave", 819, 0, 0, 0, WonderlandPosition{})
		return er
	}))
	if er := tx(c, hit); !IsRefusal(er) {
		t.Fatal("left battle", er)
	}
}
