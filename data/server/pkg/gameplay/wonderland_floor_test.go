package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func wonderClearFloorTest(e *Engine, world, actor *storage.Role, tick func()) error {
	out, err := e.WonderlandFoundation(world, actor, "getUserData", 819)
	if err != nil {
		return err
	}
	floor := out.(map[string]any)["floor"].(WonderlandFloor)
	for _, island := range floor.Islands {
		tiles := map[WonderlandPosition]int64{}
		entry := WonderlandPosition{}
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") != 251 || r.N("id") != island.ID {
				continue
			}
			raw, _ := r["mapParam"].(string)
			for _, v := range strings.Split(raw, "|") {
				bits := strings.Split(v, "=")
				xy := strings.Split(bits[0], ",")
				x, _ := strconv.ParseInt(xy[0], 10, 64)
				y, _ := strconv.ParseInt(xy[1], 10, 64)
				k, _ := strconv.ParseInt(bits[1], 10, 64)
				tiles[WonderlandPosition{x, y}] = k
				if k == 4 {
					entry = WonderlandPosition{x, y}
				}
			}
		}
		if _, err = e.WonderlandMove(world, actor, 819, island.ID, entry); err != nil {
			return err
		}
		opened := map[WonderlandPosition]bool{}
		current := entry
		var target WonderlandPosition
		for n := 0; n < 3; n++ {
			queue := []WonderlandPosition{current}
			seen := map[WonderlandPosition]bool{current: true}
			found := false
			var stand WonderlandPosition
			for len(queue) > 0 && !found {
				p := queue[0]
				queue = queue[1:]
				for _, d := range []WonderlandPosition{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					q := WonderlandPosition{p.X + d.X, p.Y + d.Y}
					if tiles[q] == 3 && !opened[q] {
						stand, target, found = p, q, true
						break
					}
					if !seen[q] && (tiles[q] == 4 || opened[q]) {
						seen[q] = true
						queue = append(queue, q)
					}
				}
			}
			if !found {
				return errors.New("test cannot find frontier")
			}
			if _, err = e.WonderlandMove(world, actor, 819, island.ID, stand); err != nil {
				return err
			}
			current = stand
			if _, _, _, err = e.WonderlandExplore(world, actor, 819, target); err != nil {
				return err
			}
			opened[target] = true
		}
		if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldEnter", 819, 1, island.ID, 0, target); err != nil {
			return err
		}
		monster := int64(0)
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") == 251 && r.N("id") == island.ID {
				monster = 5 + r.N("mapType")
			}
		}
		for n := 0; n < 3; n++ {
			tick()
			if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldOperate", 819, 1, 0, monster, WonderlandPosition{}); err != nil {
				return err
			}
		}
		if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldLeave", 819, 0, 0, 0, WonderlandPosition{}); err != nil {
			return err
		}
	}
	return nil
}

func TestWonderlandFloorDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-floor-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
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
	enter := func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandEnterFloor(rs[world], rs[accounts[0]], 819)
		return er
	}
	if er := tx(a, enter); !IsRefusal(er) {
		t.Fatal("locked next", er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		return wonderClearFloorTest(e, rs[world], rs[accounts[0]], func() { now++ })
	}))
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandHelpReceive(rs[world], rs[accounts[0]], 819, 0, WonderlandPosition{}, true)
		return er
	}))
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := enter(rs); er != nil {
			return er
		}
		return errors.New("rollback")
	})
	if er == nil {
		t.Fatal("rollback")
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u, er := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if er != nil {
			return er
		}
		if wonderFloorID(u) != 1 {
			return errors.New("rollback moved floor")
		}
		return nil
	}))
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
			er := tx(s, enter)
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
		t.Fatal("floor concurrent", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			out, er := e.WonderlandFoundation(rs[world], rs[account], "getUserData", 819)
			if er != nil {
				return er
			}
			data := out.(map[string]any)["userData"].(map[string]any)
			if data["floorId"].(int64) != int64(2-i) || data["unionData"].(map[string]any)["maxFloorId"].(int64) != 2 {
				return errors.New("actor floor isolation")
			}
		}
		rec, er := WonderlandGuardianRecipients(rs[world], rs[accounts[0]])
		if er != nil {
			return er
		}
		if len(rec) != 1 {
			return errors.New("cross floor notification")
		}
		_, er = e.WonderlandEnterFloor(rs[world], rs[accounts[1]], 819)
		return er
	}))
}
