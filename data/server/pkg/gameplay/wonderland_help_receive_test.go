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

func TestWonderlandHelpReceiveDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	prefix := fmt.Sprintf("wonder-receive-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170120), 100)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	must := func(er error) {
		t.Helper()
		if er != nil {
			t.Fatal(er)
		}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Members: map[int64]UnionMember{}}}}
		for _, account := range accounts {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		return nil
	}))
	claim := func(rs map[string]*storage.Role, who int, all bool, island int64, pos WonderlandPosition) error {
		_, er := e.WonderlandHelpReceive(rs[world], rs[accounts[who]], 819, island, pos, all)
		return er
	}
	if er := tx(a, func(rs map[string]*storage.Role) error { return claim(rs, 0, true, 0, WonderlandPosition{}) }); !IsRefusal(er) {
		t.Fatal("empty claim", er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		return wonderClearFloorTest(e, rs[world], rs[accounts[0]], func() { now++ })
	}))
	var balance int64
	var position WonderlandPosition
	check := func(rs map[string]*storage.Role, claimed int64) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		g := book.Groups["u:778"]
		n := int64(0)
		for _, guard := range g.Guardians {
			if guard.FinderReward == nil {
				return errors.New("missing new receipt")
			}
			if guard.FinderReward.Claimed {
				n++
			}
		}
		if n != claimed || Get(rs[accounts[0]], Key(13005, 101000)) != balance+claimed {
			return fmt.Errorf("receipt/assets %d/%d", n, claimed)
		}
		return nil
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		balance = Get(rs[accounts[0]], Key(13005, 101000))
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		position = book.Groups["u:778"].Guardians[1].Position
		out, er := e.WonderlandHelpLog(rs[world], rs[accounts[0]], 819)
		if er != nil {
			return er
		}
		if len(out.(map[string]any)["eventData"].([]any)) != 3 {
			return errors.New("pending log")
		}
		return check(rs, 0)
	}))
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, err := e.WonderlandEnterFloor(rs[world], rs[accounts[0]], 819)
		return err
	}); !IsRefusal(er) {
		t.Fatal("pending enter", er)
	}
	for _, bad := range []int{1, 2, 3} {
		er := tx(a, func(rs map[string]*storage.Role) error {
			switch bad {
			case 1:
				return claim(rs, 1, false, 1, position)
			case 2:
				return claim(rs, 0, false, 1, WonderlandPosition{})
			default:
				rs[accounts[0]].Set(1061, 2)
				return claim(rs, 0, true, 0, WonderlandPosition{})
			}
		})
		if !IsRefusal(er) {
			t.Fatal("invalid claim", bad, er)
		}
	}
	abort := errors.New("force rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := claim(rs, 0, true, 0, WonderlandPosition{}); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error { return check(rs, 0) }))
	// Inventory overflow cannot consume one receipt before failing the batch.
	if er := tx(a, func(rs map[string]*storage.Role) error {
		rs[accounts[0]].Set(Key(13005, 101000), 9007199254740990)
		return claim(rs, 0, true, 0, WonderlandPosition{})
	}); !IsRefusal(er) {
		t.Fatal("overflow", er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error { return check(rs, 0) }))
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			er := tx(store, func(rs map[string]*storage.Role) error {
				if i%3 == 0 {
					_, err := e.WonderlandEnterFloor(rs[world], rs[accounts[0]], 819)
					return err
				}
				return claim(rs, 0, i%3 == 1, 1, position)
			})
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
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		if er := check(rs, 3); er != nil {
			return er
		}
		u, _ := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if wonderFloorID(u) == 1 {
			now++
			_, er := e.WonderlandEnterFloor(rs[world], rs[accounts[0]], 819)
			return er
		}
		return nil
	}))
	must(tx(c, func(rs map[string]*storage.Role) error {
		u, _ := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if wonderFloorID(u) != 2 {
			return errors.New("next floor not reached")
		}
		return check(rs, 3)
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error { return claim(rs, 0, false, 1, position) }); !IsRefusal(er) {
		t.Fatal("old floor", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error { return claim(rs, 0, true, 0, WonderlandPosition{}) }); !IsRefusal(er) {
		t.Fatal("empty duplicate batch", er)
	}
	// Historical deaths without the versioned receipt never acquire a reward by reading/claiming.
	must(tx(c, func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		for _, guard := range book.Groups["u:778"].Guardians {
			guard.FinderReward = nil
		}
		return writePrivate(rs[world], wonderWorldKey, book)
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error { return claim(rs, 1, true, 0, WonderlandPosition{}) }); !IsRefusal(er) {
		t.Fatal("historical", er)
	}
	// A different guild member may land the killing hit; finder and killer
	// rewards must remain separately owned rather than following the claimant.
	now = p + 9*86400
	must(tx(c, func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		finder, killer := rs[accounts[0]], rs[accounts[1]]
		finderBefore, killerBefore := Get(finder, Key(13005, 101000)), Get(killer, Key(13005, 101000))
		for _, pt := range []WonderlandPosition{{25, 14}, {24, 14}, {26, 14}} {
			stand := WonderlandPosition{25, 14}
			if pt == (WonderlandPosition{25, 14}) {
				stand = WonderlandPosition{25, 15}
			}
			if _, er := e.WonderlandMove(rs[world], finder, 819, 1, stand); er != nil {
				return er
			}
			if _, _, _, er := e.WonderlandExplore(rs[world], finder, 819, pt); er != nil {
				return er
			}
		}
		// Exploration awards are independent of both guardian rewards.
		finderBefore = Get(finder, Key(13005, 101000))
		if _, er := e.WonderlandMove(rs[world], killer, 819, 1, WonderlandPosition{25, 14}); er != nil {
			return er
		}
		for i, r := range []*storage.Role{finder, finder, killer} {
			if i != 1 {
				if _, _, er := e.WonderlandGuardian(rs[world], r, "battleFieldEnter", 819, 1, 1, 0, WonderlandPosition{26, 14}); er != nil {
					return er
				}
			}
			now++
			if _, _, er := e.WonderlandGuardian(rs[world], r, "battleFieldOperate", 819, 1, 0, 6, WonderlandPosition{}); er != nil {
				return er
			}
		}
		if Get(killer, Key(13005, 101000)) != killerBefore+1 || Get(finder, Key(13005, 101000)) != finderBefore {
			return errors.New("finder reward granted to killer or paid early")
		}
		if er := claim(rs, 1, true, 0, WonderlandPosition{}); !IsRefusal(er) {
			return errors.New("killer claimed finder reward")
		}
		if er := claim(rs, 0, true, 0, WonderlandPosition{}); er != nil {
			return er
		}
		if Get(finder, Key(13005, 101000)) != finderBefore+1 || Get(killer, Key(13005, 101000)) != killerBefore+1 {
			return errors.New("finder/killer reward ownership")
		}
		return nil
	}))
	t.Logf("dualStore=%t concurrent mixed single/batch/enter success=%d; exactly3 finder rewards, rollback/overflow/reopen/legacy and distinct killer verified", a != b, successes.Load())
}
