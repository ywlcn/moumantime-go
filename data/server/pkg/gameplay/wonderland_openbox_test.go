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

func TestWonderlandOpenBoxDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-box-%d", time.Now().UnixNano())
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
			r.Set(Key(13005, 170120), 500)
			r.Set(Key(13005, 101000), 0)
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

	var group *WonderlandBoxGroup
	must(tx(a, func(rs map[string]*storage.Role) error {
		var er error
		group, er = wonderBoxDiscoverTest(e, rs[world], rs[accounts[0]])
		return er
	}))
	if len(group.Positions) != 24 {
		t.Fatal("not complete rectangle")
	}
	position := group.Positions[7]
	must(tx(a, func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		floor := &book.Groups["u:778"].Floor
		var current *WonderlandIsland
		for i := range floor.Islands {
			if floor.Islands[i].ID == group.Island {
				current = &floor.Islands[i]
			}
		}
		seen := map[WonderlandPosition]bool{}
		old, boxes := 0, 0
		for _, cell := range current.Lattice {
			if seen[cell.Position] {
				return errors.New("overwritten duplicate cell")
			}
			seen[cell.Position] = true
			ev := cell.Event.(map[string]any)
			if fmt.Sprint(ev["eventId"]) == "5" {
				boxes++
			} else {
				old++
			}
		}
		if boxes != 24 || old < 8 {
			return errors.New("generation overwritten old exploration")
		}
		generated, er := e.wonderGenerateBoxes(floor, current, rs[accounts[0]], group.Positions[0], 1)
		if er != nil || len(generated) != 0 {
			return errors.New("second group generated")
		}
		fake := WonderlandLattice{Position: WonderlandPosition{0, 0}, Event: map[string]any{"eventId": int64(5), "findUser": group.Finder}}
		if wonderBoxWalkable(floor, group.Island, fake) || wonderBoxWalkable(&WonderlandFloor{}, group.Island, current.Lattice[len(current.Lattice)-1]) {
			return errors.New("unowned event5 walkable")
		}
		// Authored next-floor generation is independent, without manufacturing
		// an enterFloor success or bypassing its guardian/receipt prerequisites.
		next, _, er := e.wonderFloor(2)
		if er != nil {
			return er
		}
		newCells, er := e.wonderGenerateBoxes(&next, &next.Islands[0], rs[accounts[0]], WonderlandPosition{16, 6}, 3)
		if er != nil || len(newCells) != 24 || next.BoxGroup == floor.BoxGroup {
			return errors.New("new floor group independence")
		}
		return nil
	}))
	// Both actors can traverse the unopened authoritative box group to an interior box.
	must(tx(a, func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			if _, er := e.WonderlandMove(rs[world], rs[account], 819, group.Island, position); er != nil {
				return er
			}
		}
		return nil
	}))
	openBox := func(rs map[string]*storage.Role, who int, p WonderlandPosition) error {
		_, er := e.WonderlandOpenBox(rs[world], rs[accounts[who]], 819, group.Island, p)
		return er
	}
	snapshot := func(rs map[string]*storage.Role) string {
		w, _ := rs[world].Snapshot()
		r, _ := rs[accounts[0]].Snapshot()
		return fmt.Sprint(w, r)
	}
	var before string
	must(tx(a, func(rs map[string]*storage.Role) error { before = snapshot(rs); return nil }))
	abort := errors.New("forced rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := openBox(rs, 0, position); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		rs[accounts[0]].Set(Key(13005, 170123), 9007199254740991)
		return openBox(rs, 0, position)
	}); !IsRefusal(er) {
		t.Fatal("overflow", er)
	}
	saved := now
	_, end, _ := e.activityPeriod()
	now = end
	if er := tx(a, func(rs map[string]*storage.Role) error { return openBox(rs, 0, position) }); !IsRefusal(er) {
		t.Fatal("display period", er)
	}
	now = saved
	must(tx(a, func(rs map[string]*storage.Role) error {
		if snapshot(rs) != before {
			return errors.New("rollback or refusal changed state")
		}
		return nil
	}))
	race := func(who int, targets []WonderlandPosition, expected int32) {
		t.Helper()
		var wg sync.WaitGroup
		var wins atomic.Int32
		errs := make(chan error, 12)
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				player := who
				if player < 0 {
					player = i % 2
				}
				er := tx(s, func(rs map[string]*storage.Role) error { return openBox(rs, player, targets[i%len(targets)]) })
				if er == nil {
					wins.Add(1)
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
		if wins.Load() != expected {
			t.Fatalf("concurrency wins %d", wins.Load())
		}
	}
	race(-1, []WonderlandPosition{position}, 1)
	finderWon := false
	must(tx(a, func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		finderWon = book.Groups["u:778"].Floor.BoxGroup.Opened[wonderBoxPositionKey(position)].Player == rs[accounts[0]].ID
		return nil
	}))
	finderLeft, memberLeft := int32(2), int32(0)
	if finderWon {
		finderLeft, memberLeft = 1, 1
	}
	race(0, []WonderlandPosition{group.Positions[6], group.Positions[8]}, finderLeft)
	// Member allowance is exactly one even when opening different boxes concurrently.
	race(1, []WonderlandPosition{group.Positions[1], group.Positions[13]}, memberLeft)
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		g := book.Groups["u:778"].Floor.BoxGroup
		if len(g.Opened) != 3 {
			return errors.New("reopen receipts")
		}
		if Get(rs[accounts[0]], Key(13005, 170123)) != 2 || Get(rs[accounts[1]], Key(13005, 170123)) != 1 {
			return errors.New("exact box assets")
		}
		return nil
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error { return openBox(rs, 0, group.Positions[1]) }); !IsRefusal(er) {
		t.Fatal("finder quota", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error { return openBox(rs, 1, group.Positions[6]) }); !IsRefusal(er) {
		t.Fatal("member quota", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, _, er := e.WonderlandDonate(rs[world], rs[accounts[0]], rs, 1)
		if er != nil {
			return er
		}
		if Get(rs[accounts[0]], Key(13005, 170123)) != 1 {
			return errors.New("earned box material not spent by donation")
		}
		return nil
	}))
}
func wonderBoxDiscoverTest(e *Engine, w, r *storage.Role) (*WonderlandBoxGroup, error) {
	for n := 0; n < 300; n++ {
		data, er := e.WonderlandFoundation(w, r, "getUserData", 819)
		if er != nil {
			return nil, er
		}
		out := data.(map[string]any)
		floor := out["floor"].(WonderlandFloor)
		if floor.BoxGroup != nil {
			return floor.BoxGroup, nil
		}
		ud := out["userData"].(map[string]any)
		start := ud["position"].(WonderlandPosition)
		island := ud["isLand"].(int64)
		tiles := map[WonderlandPosition]int64{}
		known := map[WonderlandPosition]bool{}
		walk := map[WonderlandPosition]bool{}
		for _, row := range e.Config.Tables["WonderlandIsland"] {
			if row.N("activity_type") == 251 && row.N("mapId") == 1 && row.N("id") == island {
				raw, _ := row["mapParam"].(string)
				for _, v := range strings.Split(raw, "|") {
					p := strings.Split(v, "=")
					xy := strings.Split(p[0], ",")
					x, _ := strconv.ParseInt(xy[0], 10, 64)
					y, _ := strconv.ParseInt(xy[1], 10, 64)
					k, _ := strconv.ParseInt(p[1], 10, 64)
					tiles[WonderlandPosition{x, y}] = k
				}
			}
		}
		for _, s := range floor.Islands {
			if s.ID == island {
				for _, c := range s.Lattice {
					known[c.Position] = true
					walk[c.Position] = c.Finish == 1
				}
			}
		}
		queue := []WonderlandPosition{start}
		seen := map[WonderlandPosition]bool{start: true}
		found := false
		var stand, target WonderlandPosition
		for len(queue) > 0 && !found {
			p := queue[0]
			queue = queue[1:]
			for _, d := range []WonderlandPosition{{0, -1}, {-1, 0}, {1, 0}, {0, 1}} {
				q := WonderlandPosition{p.X + d.X, p.Y + d.Y}
				if tiles[q] == 3 && !known[q] {
					stand, target, found = p, q, true
					break
				}
				if !seen[q] && (tiles[q] == 1 || tiles[q] == 2 || tiles[q] == 4 || walk[q]) {
					seen[q] = true
					queue = append(queue, q)
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("no box frontier after %d", n)
		}
		if _, er = e.WonderlandMove(w, r, 819, island, stand); er != nil {
			return nil, er
		}
		if _, _, _, er = e.WonderlandExplore(w, r, 819, target); er != nil {
			return nil, er
		}
	}
	return nil, fmt.Errorf("box not generated")
}
