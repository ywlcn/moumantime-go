package gameplay

import (
	"encoding/json"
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

func TestWonderlandIslandListDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-island-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-c"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(7001, "leader-before")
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
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Leader: 35001, Flag: 1, Members: map[int64]UnionMember{}}}}
		u.Guilds[779] = &UnionData{ID: 779, Leader: 35003, Members: map[int64]UnionMember{35003: {ID: 35003, Account: accounts[2], Job: 1}}}
		for _, account := range accounts[:2] {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account, Job: 1}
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

	must(tx(a, func(rs map[string]*storage.Role) error {
		return wonderClearFloorTest(e, rs[world], rs[accounts[0]], func() { now++ })
	}))

	read := func(rs map[string]*storage.Role, account string) ([]WonderlandIslandSummary, error) {
		before, _ := json.Marshal(rs)
		out, er := e.WonderlandIslandList(rs[world], rs[account], 819)
		if er != nil {
			return nil, er
		}
		after, _ := json.Marshal(rs)
		if string(before) != string(after) {
			return nil, errors.New("list mutated state")
		}
		return out.(map[string]any)["islandData"].([]WonderlandIslandSummary), nil
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		x, er := read(rs, accounts[0])
		if er != nil {
			return er
		}
		if len(x) != 3 {
			return errors.New("island count")
		}
		for _, r := range x {
			if r.Keys != 1 || r.Progress <= 0 || r.Progress >= 1000 {
				return errors.New("real completed floor state")
			}
		}
		y, er := read(rs, accounts[1])
		if er != nil {
			return er
		}
		bx, _ := json.Marshal(x)
		by, _ := json.Marshal(y)
		if string(bx) != string(by) {
			return errors.New("shared view mismatch")
		}
		z, er := read(rs, accounts[2])
		if er != nil {
			return er
		}
		for _, r := range z {
			if r.Keys != 0 || r.Progress != 0 {
				return errors.New("other guild leaked")
			}
		}
		if _, er = e.WonderlandHelpReceive(rs[world], rs[accounts[0]], 819, 0, WonderlandPosition{}, true); er != nil {
			return er
		}
		_, er = e.WonderlandEnterFloor(rs[world], rs[accounts[0]], 819)
		return er
	}))
	readProgress := func(rs map[string]*storage.Role) (int64, error) {
		out, er := e.WonderlandFoundation(rs[world], rs[accounts[0]], "getUserData", 819)
		if er != nil {
			return 0, er
		}
		return out.(map[string]any)["userData"].(map[string]any)["unionData"].(map[string]any)["maxFloorExploreProgress"].(int64), nil
	}
	abort := errors.New("forced rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := wonderIslandDiscoverTest(e, rs[world], rs[accounts[0]]); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		v, er := readProgress(rs)
		if er != nil {
			return er
		}
		if v != 0 {
			return errors.New("exploration escaped rollback")
		}
		return wonderIslandDiscoverTest(e, rs[world], rs[accounts[0]])
	}))
	check := func(rs map[string]*storage.Role) error {
		x, er := read(rs, accounts[0])
		if er != nil {
			return er
		}
		if len(x) != 3 || x[0].Progress <= 0 || x[0].Keys != 0 || x[1].Progress != 0 {
			return errors.New("floor two real progress")
		}
		y, er := read(rs, accounts[1])
		if er != nil {
			return er
		}
		if y[0].Keys != 1 {
			return errors.New("peer floor moved")
		}
		v, er := readProgress(rs)
		if er != nil {
			return er
		}
		if v <= 0 || v >= x[0].Progress {
			return errors.New("weighted highest floor progress")
		}
		return nil
	}
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			if er := tx(store, check); er != nil {
				errs <- er
			} else {
				successes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	if successes.Load() != 12 {
		t.Fatal("read concurrency", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, check))
	for _, mode := range []string{"foreign", "unregistered", "membership", "old-period", "legacy-server", "fake-island", "fake-progress", "fake-lattice", "fake-floor"} {
		if er := tx(c, func(rs map[string]*storage.Role) error {
			r := rs[accounts[0]]
			u, er := readPrivate[*WonderlandUser](r, wonderUserKey)
			if er != nil {
				return er
			}
			book, er := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
			if er != nil {
				return er
			}
			g := book.Groups[u.Group]
			switch mode {
			case "foreign":
				r.Set(1061, 2)
			case "unregistered":
				delete(r.Data, wonderUserKey)
			case "membership":
				unions, er := ReadUnions(rs[world])
				if er != nil {
					return er
				}
				delete(unions.Guilds[778].Members, r.ID)
				if er = writePrivate(rs[world], "unions", unions); er != nil {
					return er
				}
			case "old-period":
				book.Period--
			case "legacy-server":
				g.Server = 0
			case "fake-island":
				g.Floors[2].Islands[0].ID = 999
			case "fake-progress":
				g.Floors[2].Islands[0].Progress = 1000
			case "fake-lattice":
				g.Floors[2].Islands[0].Lattice = append(g.Floors[2].Islands[0].Lattice, g.Floors[2].Islands[0].Lattice[0])
			case "fake-floor":
				g.MemberFloors[r.ID] = 1
			}
			if er = writePrivate(rs[world], wonderWorldKey, book); er != nil {
				return er
			}
			_, er = e.WonderlandIslandList(rs[world], r, 819)
			return er
		}); !IsRefusal(er) {
			t.Fatal(mode, er)
		}
	}
	must(tx(c, check))
	_, end, _ := e.activityPeriod()
	now = end
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandIslandList(rs[world], rs[accounts[0]], 819)
		return er
	}); !IsRefusal(er) {
		t.Fatal("expired", er)
	}
}
func wonderIslandDiscoverTest(e *Engine, world, actor *storage.Role) error {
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
		for n := 0; n < 1; n++ {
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

		return nil
	}
	return nil
}
