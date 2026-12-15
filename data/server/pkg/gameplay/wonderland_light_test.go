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

func TestWonderlandLightDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-light-%d", time.Now().UnixNano())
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

	source := WonderlandPosition{23, 13}
	cross := func(p WonderlandPosition) []WonderlandPosition {
		return []WonderlandPosition{p, {p.X, p.Y - 1}, {p.X - 1, p.Y}, {p.X, p.Y + 1}, {p.X + 1, p.Y}}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		w, r := rs[world], rs[accounts[0]]
		for _, step := range [][2]WonderlandPosition{{{25, 15}, {25, 14}}, {{25, 14}, {24, 14}}, {{25, 14}, {26, 14}}, {{24, 14}, {24, 13}}, {{24, 14}, {23, 14}}, {{23, 14}, {23, 13}}} {
			if _, er := e.WonderlandMove(w, r, 819, 1, step[0]); er != nil {
				return er
			}
			if _, _, _, er := e.WonderlandExplore(w, r, 819, step[1]); er != nil {
				return er
			}
		}
		if Get(r, Key(13005, 170120)) != 94 {
			return errors.New("lamp discovery energy")
		}
		book, _ := readPrivate[*WonderlandWorld](w, wonderWorldKey)
		c := book.Groups["u:778"].Floor.Islands[0].Lattice[5]
		if c.Finish != 0 || c.Position != source {
			return errors.New("lamp generation")
		}
		return nil
	}))
	use := func(rs map[string]*storage.Role, who int, ps []WonderlandPosition) (*WonderlandChoiceResult, error) {
		return e.WonderlandLight(rs[world], rs[accounts[who]], 819, 1, source, ps)
	}
	selected := cross(WonderlandPosition{23, 13})
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandMove(rs[world], rs[accounts[1]], 819, 1, WonderlandPosition{23, 14})
		return er
	}))
	for _, ps := range [][]WonderlandPosition{nil, {{23, 13}, {23, 13}, {22, 13}, {23, 14}, {24, 13}}, cross(WonderlandPosition{-1, 0})} {
		if er := tx(a, func(rs map[string]*storage.Role) error { _, er := use(rs, 0, ps); return er }); !IsRefusal(er) {
			t.Fatal("malformed cross", er)
		}
	}
	if er := tx(a, func(rs map[string]*storage.Role) error { _, er := use(rs, 1, selected); return er }); !IsRefusal(er) {
		t.Fatal("foreign lamp", er)
	}
	var before string
	snapshot := func(rs map[string]*storage.Role) string {
		w, _ := rs[world].Snapshot()
		r, _ := rs[accounts[0]].Snapshot()
		return fmt.Sprint(w, r)
	}
	must(tx(a, func(rs map[string]*storage.Role) error { before = snapshot(rs); return nil }))
	activeNow := now
	_, end, _ := e.activityPeriod()
	now = end
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, _, _, er := e.WonderlandExplore(rs[world], rs[accounts[0]], 819, WonderlandPosition{23, 15})
		return er
	}); !IsRefusal(er) {
		t.Fatal("display period accepted ordinary exploration", er)
	}
	for _, ps := range [][]WonderlandPosition{selected, cross(WonderlandPosition{0, 0})} {
		if er := tx(a, func(rs map[string]*storage.Role) error { _, er := use(rs, 0, ps); return er }); !IsRefusal(er) {
			t.Fatal("display period accepted light", er)
		}
	}
	now = activeNow
	must(tx(a, func(rs map[string]*storage.Role) error {
		if snapshot(rs) != before {
			return errors.New("display period changed state")
		}
		return nil
	}))
	abort := errors.New("rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if _, er := use(rs, 0, selected); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		if snapshot(rs) != before {
			return errors.New("rollback changed state")
		}
		return nil
	}))
	// Failure while granting a revealed tile must also leave the consumed source
	// and all progress untouched in the authoritative transaction.
	if er := tx(a, func(rs map[string]*storage.Role) error {
		rs[accounts[0]].Set(Key(13005, 101000), 9007199254740991)
		_, er := use(rs, 0, selected)
		return er
	}); !IsRefusal(er) {
		t.Fatal("reward overflow", er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		if snapshot(rs) != before {
			return errors.New("reward failure changed state")
		}
		return nil
	}))
	// Original UI permits a border cross with negative off-map arms, including
	// an entirely useless selection after confirmation. It still consumes source.
	if er := tx(a, func(rs map[string]*storage.Role) error {
		v, er := use(rs, 0, cross(WonderlandPosition{0, 0}))
		if er != nil {
			return er
		}
		if len(v.Response.(map[string]any)["lightExploreResult"].([]any)) != 0 {
			return errors.New("wall revealed")
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal("border", er)
	}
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
			er := tx(s, func(rs map[string]*storage.Role) error {
				u, _ := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
				position := u.Position
				v, er := use(rs, 0, selected)
				if er != nil {
					return er
				}
				results := v.Response.(map[string]any)["lightExploreResult"].([]any)
				if len(results) != 2 {
					return fmt.Errorf("new reveal count %d", len(results))
				}
				u, _ = readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
				if u.Position != position || Get(rs[accounts[0]], Key(13005, 170120)) != 94 {
					return errors.New("light moved/spent")
				}
				if Get(rs[accounts[0]], Key(13005, 101000)) != 4 {
					return errors.New("light jade reward duplicated or missing")
				}
				return nil
			})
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
	if wins.Load() != 1 {
		t.Fatal("concurrent wins", wins.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		cells := book.Groups["u:778"].Floor.Islands[0].Lattice
		if len(cells) != 8 || cells[5].Finish != 1 || cells[2].Finish != 0 || cells[3].Finish != 0 {
			return errors.New("reopen/old event changed")
		}
		for i, c := range cells {
			event := c.Event.(map[string]any)
			if i != 5 && fmt.Sprint(event["eventId"]) == "7" {
				return errors.New("light recursively generated lamp")
			}
		}
		return nil
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error { _, er := use(rs, 0, selected); return er }); !IsRefusal(er) {
		t.Fatal("duplicate reopen", er)
	}
}
