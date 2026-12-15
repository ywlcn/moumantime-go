package gameplay

import (
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"

	"testing"
	"time"
)

func TestSixCampHomeLegacyEnteredRoleStartsIncome(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	actor := &storage.Role{ID: 1, Account: "legacy-home-test", Attributes: map[string]any{}}
	actor.Set(Key(2004, 1034), true)
	shared := &storage.Role{ID: 2, Account: "legacy-home-world", Attributes: map[string]any{}}
	if err = writePrivate(shared, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: actor.Account}}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SixCampBase(shared, actor, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); err != nil {
		t.Fatal(err)
	}
	_, _, _, key, err := e.sixCampHomeState(shared, actor)
	if err != nil {
		t.Fatal(err)
	}
	delete(actor.Data, key) // Old deployment had entry state but no home ledger.
	players := map[string]*storage.Role{actor.Account: actor}
	if err = e.sixCampHomeSettle(shared, players, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if err = e.sixCampHomeSettle(shared, players, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	_, home, _, _, err := e.sixCampHomeState(shared, actor)
	if err != nil {
		t.Fatal(err)
	}
	total := int64(0)
	for _, n := range home.Fame {
		total += n
	}
	if total != 1 {
		t.Fatal("legacy entry never started income", total)
	}
}

func TestSixCampHomeActualCityArrivalIncome(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var baseline []int64
	for _, mode := range []string{"offline", "actorFirst", "reversePoll"} {
		t.Run(mode, func(t *testing.T) {
			now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
			stamp := time.Now().UnixNano()
			root := fmt.Sprintf("six-camp-battle-%d", stamp)
			world := root + "-world"
			p1, p2 := root+"-one", root+"-two"
			id := stamp / 1000
			makers := map[string]func() *storage.Role{world: func() *storage.Role { return &storage.Role{ID: id + 99, Account: world, Attributes: map[string]any{}} }}
			for index, acc := range []string{p1, p2} {
				makers[acc] = func() *storage.Role {
					return &storage.Role{ID: id + int64(index), Account: acc, Attributes: map[string]any{}}
				}
			}
			transact := func(store *storage.Store, fn func(map[string]*storage.Role) error) error {
				_, er := store.TransactionMany(makers, fn)
				return er
			}
			err = transact(a, func(rs map[string]*storage.Role) error {
				u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: rs[p1].ID, Members: map[int64]UnionMember{}}}}
				for _, acc := range []string{p1, p2} {
					r := rs[acc]
					u.Guilds[71].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
					r.Set(Key(2004, 1034), true)
					r.Set(Key(2021, 1), 101)
					r.Set(Key(55099, 1), 1000000)
				}
				if er := writePrivate(rs[world], "unions", u); er != nil {
					return er
				}
				for _, acc := range []string{p1, p2} {
					if _, er := e.SixCampBase(rs[world], rs[acc], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
						return er
					}
					if _, er := e.SixCampMilitary(rs[world], rs[acc], "syncPower", gameconfig.Row{"activityId": 812}); er != nil {
						return er
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			now = now.Add(200 * time.Minute)
			var route []int64
			err = transact(a, func(rs map[string]*storage.Role) error {
				for _, acc := range []string{p1, p2} {
					if _, er := e.SixCampMilitary(rs[world], rs[acc], "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 200}}}); er != nil {
						return er
					}
				}
				home := Get(rs[p1], Key(44147, 1))
				homeCity := cfg.Get("SixCampTile", home).N("city")
				queue := [][]int64{{home}}
				seen := map[int64]bool{home: true}
				for len(queue) > 0 && route == nil {
					path := queue[0]
					queue = queue[1:]
					for _, tile := range cfg.Tables["SixCampTile"] {
						tid := tile.N("tid")
						if tile.N("mapType") != 1 || seen[tid] || !sixCampNear(cfg.Get("SixCampTile", path[len(path)-1]), tile) {
							continue
						}
						seen[tid] = true
						next := append(append([]int64{}, path...), tid)
						if tile.N("city") > 0 && tile.N("city") != homeCity {
							route = next
							break
						}
						queue = append(queue, next)
					}
				}
				return nil
			})
			if err != nil || len(route) < 3 {
				t.Fatal("actual city path missing", err, route)
			}
			asAny := func(ids []int64) []any {
				out := []any{}
				for _, id := range ids {
					out = append(out, id)
				}
				return out
			}
			poll := func(db *storage.Store, who string) error {
				return transact(db, func(rs map[string]*storage.Role) error {
					other := p1
					if who == p1 {
						other = p2
					}
					return e.SixCampGroupClock(rs[world], rs[who], []*storage.Role{rs[other]})
				})
			}
			for index := 1; index < len(route)-1; index++ {
				err = transact(a, func(rs map[string]*storage.Role) error {
					_, er := e.SixCampMove(rs[world], rs[p1], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": asAny(route[index-1 : index+1]), "homePathList": asAny(route[:index+1])})
					return er
				})
				if err != nil {
					t.Fatal(err)
				}
				now = now.Add(15001 * time.Millisecond)
				if er := poll(a, p1); er != nil {
					t.Fatal(er)
				}
			}
			start := now
			err = transact(a, func(rs map[string]*storage.Role) error {
				if _, er := e.SixCampMove(rs[world], rs[p2], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": asAny(route), "homePathList": asAny(route)}); er != nil {
					return er
				}
				_, er := e.SixCampMove(rs[world], rs[p1], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": asAny(route[len(route)-2:]), "homePathList": asAny(route)})
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
			if mode != "offline" {
				now = start.Add(15001 * time.Millisecond)
				who := p1
				if mode == "reversePoll" {
					who = p2
				}
				if er := poll(b, who); er != nil {
					t.Fatal(er)
				}
			}
			now = start.Add(10 * time.Minute)
			if er := poll(a, p2); er != nil {
				t.Fatal(er)
			}
			target, err := e.sixCampCanonicalTile(route[len(route)-1])
			if err != nil {
				t.Fatal(err)
			}
			outcome := []int64{}
			err = transact(a, func(rs map[string]*storage.Role) error {
				for _, acc := range []string{p1, p2} {
					_, home, _, _, er := e.sixCampHomeState(rs[world], rs[acc])
					if er != nil {
						return er
					}
					if home.Fame[target] != 9 {
						return fmt.Errorf("new city earned %d, want 9 since actual arrival", home.Fame[target])
					}
					outcome = append(outcome, home.Fame[target])
				}
				if Get(rs[p1], Key(38147, target)) != 1 || Get(rs[p1], Key(19147, 1)) >= 200 {
					return fmt.Errorf("city was not actually conquered")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if baseline == nil {
				baseline = outcome
			} else if !reflect.DeepEqual(baseline, outcome) {
				t.Fatal("city income depends on polling", baseline, outcome)
			}
		})
	}
}
