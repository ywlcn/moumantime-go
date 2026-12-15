package gameplay

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSixCampHomeEventOrderRollbackConcurrentReopen(t *testing.T) {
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
					r.Set(Key(55099, 1), 10000)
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
			now = now.Add(10 * time.Minute)
			var route []int64
			err = transact(a, func(rs map[string]*storage.Role) error {
				for _, acc := range []string{p1, p2} {
					if _, er := e.SixCampMilitary(rs[world], rs[acc], "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}}); er != nil {
						return er
					}
				}
				r := rs[p1]
				home := Get(r, Key(44147, 1))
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
						next := append(append([]int64{}, path...), tid)
						if Get(r, Key(38147, tid)) == Get(r, 26147) {
							seen[tid] = true
							queue = append(queue, next)
						} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
							route = next
							break
						}
					}
				}
				if route == nil {
					return errors.New("no real adjacent neutral NPC target")
				}
				raw := []any{}
				for _, x := range route {
					raw = append(raw, x)
				}
				_, er := e.SixCampMove(rs[world], r, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw})
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
			now = now.Add(5 * time.Second)
			err = transact(a, func(rs map[string]*storage.Role) error {
				if er := e.SixCampGroupClock(rs[world], rs[p2], []*storage.Role{rs[p1]}); er != nil {
					return er
				}
				raw := []any{}
				for _, x := range route {
					raw = append(raw, x)
				}
				_, er := e.SixCampMove(rs[world], rs[p2], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw})
				return er
			})
			if err != nil {
				t.Fatal(err)
			}
			target := route[len(route)-1]
			finalNow := now.Add(time.Hour)
			poll := func(store *storage.Store, who string, abort bool) error {
				return transact(store, func(rs map[string]*storage.Role) error {
					other := p1
					if who == p1 {
						other = p2
					}
					if er := e.SixCampGroupClock(rs[world], rs[who], []*storage.Role{rs[other]}); er != nil {
						return er
					}
					if abort {
						return errors.New("abort battle")
					}
					return nil
				})
			}
			now = finalNow
			if er := poll(a, p2, true); er == nil {
				t.Fatal("battle rollback missing")
			}
			unchanged, er := b.LoadOrCreate(p1, makers[p1])
			if er != nil || Get(unchanged, Key(19147, 1)) != 10 || Get(unchanged, Key(13005, 139002)) != 0 {
				t.Fatal("rolled back battle leaked", er)
			}
			period, _, _ := e.activityPeriod()
			rollbackHome, er := readPrivate[*SixCampHomeRole](unchanged, fmt.Sprintf("six-camp:home:%d:71", period))
			if er != nil {
				t.Fatal(er)
			}
			rollbackFame := int64(0)
			for _, n := range rollbackHome.Fame {
				rollbackFame += n
			}
			if rollbackFame != 10 {
				t.Fatal("rolled back income leaked", rollbackFame)
			}
			if mode != "offline" {
				who := p1
				if mode == "reversePoll" {
					who = p2
				}
				if er := poll(a, who, false); er != nil {
					t.Fatal(er)
				}
			}
			var wg sync.WaitGroup
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					store := a
					if i%2 == 1 {
						store = b
					}
					who := p1
					if i%3 == 0 {
						who = p2
					}
					if er := poll(store, who, false); er != nil {
						t.Error(er)
					}
				}(i)
			}
			wg.Wait()
			c := open()
			defer c.Close()
			one, er := c.LoadOrCreate(p1, makers[p1])
			if er != nil {
				t.Fatal(er)
			}
			two, er := c.LoadOrCreate(p2, makers[p2])
			if er != nil {
				t.Fatal(er)
			}
			shared, er := c.LoadOrCreate(world, makers[world])
			if er != nil {
				t.Fatal(er)
			}
			report, er := e.SixCampBattleQuery(shared, one, gameconfig.Row{"activityId": 812, "tileTid": target})
			if er != nil {
				t.Fatal(er)
			}
			frame := report.(map[string]any)
			results := []int64{Get(one, Key(19147, 1)), Get(two, Key(19147, 1)), Get(one, Key(13005, 139002)), Get(two, Key(13005, 139002)), Get(one, Key(38147, target)), gameconfig.Number(frame["round"])}
			if results[0] >= 10 || results[0] <= 0 || results[1] != 10 || results[2] <= 0 || results[3] != 0 || results[4] != 1 || results[5] != 1 {
				t.Fatal("battle missing real attrition/capture or duplicated reward", results)
			}
			for _, player := range []*storage.Role{one, two} {
				_, home, _, _, er := e.sixCampHomeState(shared, player)
				if er != nil {
					t.Fatal(er)
				}
				total := int64(0)
				for _, n := range home.Fame {
					total += n
				}
				if total != 70 {
					t.Fatal("offline or poll order changed actual city fame", total)
				}
				results = append(results, total)
			}
			if baseline == nil {
				baseline = results
			} else if !reflect.DeepEqual(baseline, results) {
				t.Fatal("poll order changed outcome", baseline, results)
			}
			wins := make(chan bool, 12)
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					db := a
					if i%2 == 1 {
						db = b
					}
					er := transact(db, func(rs map[string]*storage.Role) error {
						_, er := e.SixCampHome(rs[world], rs[p1], "receiveReputationReward", gameconfig.Row{"activityId": 812})
						return er
					})
					if er != nil && !IsRefusal(er) {
						t.Error(er)
					}
					wins <- er == nil
				}(i)
			}
			wg.Wait()
			close(wins)
			count := 0
			for won := range wins {
				if won {
					count++
				}
			}
			if count != 1 {
				t.Fatal("duplicate concurrent fame reward", count)
			}
			d := open()
			defer d.Close()
			claimed, er := d.LoadOrCreate(p1, makers[p1])
			if er != nil || Get(claimed, Key(13005, 110193)) != 70 {
				t.Fatal("reopened fame reward mismatch", er)
			}

		})
	}
}
