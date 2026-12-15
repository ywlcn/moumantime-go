package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWonderlandPvpNaturalProducer(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	w := &storage.Role{Account: "pvp-producer-world", Attributes: map[string]any{}}
	r := teamPveTestRole(t, e, 93001, "pvp-producer")
	r.Set(Key(2004, 6160), 1)
	r.Set(Key(2004, 116), 1)
	r.Set(5015, 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(13005, 170120), 1000)
	other := teamPveTestRole(t, e, r.ID+1, r.Account+"-other")
	other.Set(Key(2004, 6160), 1)
	other.Set(Key(2004, 116), 1)
	other.Set(5015, 1)
	other.Set(Key(1024, 1), 102001)
	other.Set(1061, 1)
	r.Set(1061, 1)
	unions := &UnionRegistry{Guilds: map[int64]*UnionData{777: {ID: 777, Level: 1, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account, Job: 4}}}, 778: {ID: 778, Level: 1, Leader: other.ID, Members: map[int64]UnionMember{other.ID: {ID: other.ID, Account: other.Account, Job: 4}}}}}
	if err := writePrivate(w, "unions", unions); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WonderlandFoundation(w, other, "enterActivity", 819); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WonderlandFoundation(w, r, "enterActivity", 819); err != nil {
		t.Fatal(err)
	}
	tiles := []WonderlandPosition{}
	terrain := map[WonderlandPosition]int64{}
	for _, row := range e.Config.Tables["WonderlandIsland"] {
		if row.N("activity_type") != 251 || row.N("id") != 1 {
			continue
		}
		raw, _ := row["mapParam"].(string)
		for _, v := range strings.Split(raw, "|") {
			a := strings.Split(v, "=")
			if len(a) != 2 {
				continue
			}
			xy := strings.Split(a[0], ",")
			x, _ := strconv.ParseInt(xy[0], 10, 64)
			y, _ := strconv.ParseInt(xy[1], 10, 64)
			kind, _ := strconv.ParseInt(a[1], 10, 64)
			terrain[WonderlandPosition{x, y}] = kind
			if kind == 3 {
				tiles = append(tiles, WonderlandPosition{x, y})
			}
		}
		break
	}
	for iteration := 0; iteration < 80; iteration++ {
		u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
		book, _ := readPrivate[*WonderlandWorld](w, wonderWorldKey)
		g := book.Groups[u.Group]
		opened := map[WonderlandPosition]bool{}
		walked := map[WonderlandPosition]bool{}
		for _, c := range g.Floor.Islands[0].Lattice {
			opened[c.Position] = true
			walked[c.Position] = c.Finish == 1 || wonderBoxWalkable(&g.Floor, 1, c)
			if event, ok := c.Event.(map[string]any); ok && fmt.Sprint(event["eventId"]) == "3" {
				t.Logf("natural pvp generated after %d authored discoveries", len(opened))
				return
			}
		}
		progressed := false
		reachable := map[WonderlandPosition]bool{u.Position: true}
		queue := []WonderlandPosition{u.Position}
		for len(queue) > 0 {
			q := queue[0]
			queue = queue[1:]
			for _, d := range []WonderlandPosition{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				n := WonderlandPosition{q.X + d.X, q.Y + d.Y}
				k := terrain[n]
				if !reachable[n] && (k == 1 || k == 2 || k == 4 || walked[n]) {
					reachable[n] = true
					queue = append(queue, n)
				}
			}
		}
		for _, target := range tiles {
			if opened[target] {
				continue
			}
			for _, d := range []WonderlandPosition{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				stand := WonderlandPosition{target.X + d.X, target.Y + d.Y}
				if !reachable[stand] {
					continue
				}
				if _, err := e.WonderlandMove(w, r, 819, 1, stand); err != nil {
					continue
				}
				if _, _, _, err := e.WonderlandExplore(w, r, 819, target); err != nil {
					continue
				}
				fresh, _ := readPrivate[*WonderlandWorld](w, wonderWorldKey)
				for _, cell := range fresh.Groups[u.Group].Floor.Islands[0].Lattice {
					if cell.Position != target {
						continue
					}
					ev, ok := cell.Event.(map[string]any)
					if !ok {
						continue
					}
					switch fmt.Sprint(ev["eventId"]) {
					case "9":
						if _, _, err := e.WonderlandGuardian(w, r, "battleFieldEnter", 819, 1, 1, 0, target); err != nil {
							t.Fatal(err)
						}
						guardian := wonderGuardians(fresh.Groups[u.Group], 1)[1]
						for n := 0; n < 3; n++ {
							now++
							if _, _, err := e.WonderlandGuardian(w, r, "battleFieldOperate", 819, 1, 0, guardian.Monster, WonderlandPosition{}); err != nil {
								t.Fatal(err)
							}
						}
						if _, _, err := e.WonderlandGuardian(w, r, "battleFieldLeave", 819, 0, 0, 0, WonderlandPosition{}); err != nil {
							t.Fatal(err)
						}
					case "4":
						if _, err := e.WonderlandChoose(w, r, 819, 1, 0, target); err != nil {
							t.Fatal(err)
						}
					case "5":
						if _, err := e.WonderlandOpenBox(w, r, 819, 1, target); err != nil {
							t.Fatal(err)
						}
					}
				}
				progressed = true
				break
			}
			if progressed {
				break
			}
		}
		if !progressed {
			t.Fatal("authored frontier cannot reach local pvp producer")
		}
	}
	t.Fatal("local pvp producer never generated")
}

func TestWonderlandPvpTransactions(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(p+2*86400, 0) }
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("wonder-pvp-%d-world", stamp)
	acc := fmt.Sprintf("wonder-pvp-%d-role", stamp)
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, acc: func() *storage.Role {
		r := teamPveTestRole(t, e, stamp/1000, acc)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 170120), 10)
		r.Set(Key(13005, 101000), 0)
		return r
	}}
	makers[acc+"-other"] = func() *storage.Role { r := makers[acc](); r.ID++; r.Account = acc + "-other"; return r }
	pos := WonderlandPosition{25, 14}
	_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r, w := rs[acc], rs[world]
		other := rs[acc+"-other"]
		other.Set(Key(2004, 6160), 1)
		other.Set(Key(2004, 116), 1)
		other.Set(5015, 1)
		other.Set(Key(1024, 1), 102001)
		other.Set(1061, 1)
		r.Set(1061, 1)
		unions := &UnionRegistry{Guilds: map[int64]*UnionData{777: {ID: 777, Level: 1, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account, Job: 4}}}, 778: {ID: 778, Level: 1, Leader: other.ID, Members: map[int64]UnionMember{other.ID: {ID: other.ID, Account: other.Account, Job: 4}}}}}
		if err := writePrivate(w, "unions", unions); err != nil {
			t.Fatal(err)
		}
		if _, err := e.WonderlandFoundation(w, other, "enterActivity", 819); err != nil {
			t.Fatal(err)
		}
		if _, er := e.WonderlandFoundation(w, r, "enterActivity", 819); er != nil {
			return er
		}
		if _, er := e.WonderlandMove(w, r, 819, 1, WonderlandPosition{25, 15}); er != nil {
			return er
		}
		if _, _, _, er := e.WonderlandExplore(w, r, 819, pos); er != nil {
			return er
		}
		r.Set(Key(13005, 170120), 10)
		r.Set(Key(13005, 101000), 0)
		u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
		book, _ := readPrivate[*WonderlandWorld](w, wonderWorldKey)
		g := book.Groups[u.Group]
		event, er := e.wonderPvpEvent(w, book, g, r, u, pos)
		if er != nil {
			return er
		}
		if event == nil {
			return errors.New("actual opponent not published")
		}
		g.Floor.Islands[0].Lattice = []WonderlandLattice{{Position: pos, Finish: 0, Event: event}}
		return writePrivate(w, wonderWorldKey, book)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r, w := rs[acc], rs[world]
		for _, v := range []struct {
			activity, island int64
			pos              WonderlandPosition
		}{{818, 1, pos}, {819, 2, pos}, {819, 1, WonderlandPosition{0, 0}}} {
			if _, _, _, er := e.WonderlandPvp(w, r, v.activity, v.island, v.pos); !IsRefusal(er) {
				return errors.New("invalid pvp accepted")
			}
		}
		if Get(r, Key(13005, 170120)) != 10 || Get(r, Key(13005, 101000)) != 0 {
			return errors.New("denial changed assets")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, seq, index int64, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.LimitedReceipt(rs[acc], nonce, seq, "pvp", index, func(r *storage.Role) (any, error) {
				v, _, _, x := e.WonderlandPvp(rs[world], r, 819, 1, pos)
				return v, x
			})
			if x == nil && abort {
				return errors.New("planned rollback")
			}
			return x
		})
		return out, er
	}
	if _, err = query(a, 1, 0, true); err == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 170120)) != 10 || Get(r, Key(13005, 101000)) != 0 {
		t.Fatal("rollback leaked")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := query(st, 1, 0, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 170120)) != 9 || Get(r, Key(13005, 101000)) != 1 {
		t.Fatal("duplicate pvp reward")
	}
	first, err := query(a, 1, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = query(a, 2, 0, false); !IsRefusal(err) {
		t.Fatal("received box accepted")
	}
	last := first
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(13005, 170120)) != 9 || Get(r, Key(13005, 101000)) != 1 {
		t.Fatal("reopen not conserved")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		detail, er := e.WonderlandDetail(r)
		if er != nil {
			t.Fatal(er)
		}
		raw, _ := json.MarshalIndent(map[string]any{"first": first, "last": last, "detail": detail}, "", "  ")
		if er = os.WriteFile(filepath.Join(d, "pvp-wire.json"), raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	t.Logf("dualStore=%v energy1 copper1 concurrent12 rollback reopen PASS; explicit isolated pvp fixture", a != b)
}
