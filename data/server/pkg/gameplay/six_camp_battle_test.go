package gameplay

import (
	"encoding/json"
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

func TestSixCampBattleEventOrderRollbackConcurrentReopen(t *testing.T) {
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
			rolledWorld, er := b.LoadOrCreate(world, makers[world])
			if er != nil {
				t.Fatal(er)
			}
			if seq, er := SixCampBroadcastCursor(rolledWorld); er != nil || seq != 0 {
				t.Fatal("rolled back capture broadcast", seq, er)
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
			if seq, er := SixCampBroadcastCursor(shared); er != nil || seq != 1 {
				t.Fatal("replayed capture broadcast", seq, er)
			}
			notices, er := SixCampCapturePushes(shared, one.ID, 0, world)
			if er != nil || len(notices) != 1 {
				t.Fatal("missing capture notice", notices, er)
			}
			op, payload, er := notices[0].Refresh(shared)
			if er != nil || op != 10230005 {
				t.Fatal(op, payload, er)
			}
			entry := payload.(map[string]any)["broadList"].([]any)[0].(map[string]any)
			if entry["tile"] != target || entry["unionId"] != int64(71) || entry["broadType"] != 3 {
				t.Fatal("native broadcast shape", entry)
			}
			if again, er := SixCampCapturePushes(shared, one.ID, 1, world); er != nil || len(again) != 0 {
				t.Fatal("cursor replay", again, er)
			}
			if foreign, er := SixCampCapturePushes(shared, -1, 0, world); er != nil || len(foreign) != 0 {
				t.Fatal("foreign viewer", foreign, er)
			}
			frame := report.(map[string]any)
			results := []int64{Get(one, Key(19147, 1)), Get(two, Key(19147, 1)), Get(one, Key(13005, 139002)), Get(two, Key(13005, 139002)), Get(one, Key(38147, target)), gameconfig.Number(frame["round"])}
			if results[0] >= 10 || results[0] <= 0 || results[1] != 10 || results[2] <= 0 || results[3] != 0 || results[4] != 1 || results[5] != 1 {
				t.Fatal("battle missing real attrition/capture or duplicated reward", results)
			}
			if baseline == nil {
				baseline = results
			} else if !reflect.DeepEqual(baseline, results) {
				t.Fatal("poll order changed outcome", baseline, results)
			}
			if p := os.Getenv("SHIGUANG_SIX_CAMP_BATTLE_FIXTURE"); p != "" && mode == "offline" {
				raw, er := json.MarshalIndent(map[string]any{"frame": frame, "target": target, "route": route, "outcomes": results}, "", "  ")
				if er != nil {
					t.Fatal(er)
				}
				if er = os.WriteFile(p, raw, 0600); er != nil {
					t.Fatal(er)
				}
			}
			if mode == "offline" {
				now = now.Add(100 * time.Minute)
				var invasion []int64
				err = transact(a, func(rs map[string]*storage.Role) error {
					u, er := ReadUnions(rs[world])
					if er != nil {
						return er
					}
					delete(u.Guilds[71].Members, rs[p2].ID)
					u.Guilds[72] = &UnionData{ID: 72, Leader: rs[p2].ID, Members: map[int64]UnionMember{rs[p2].ID: {ID: rs[p2].ID, Account: p2}}}
					if er = writePrivate(rs[world], "unions", u); er != nil {
						return er
					}
					if _, er = e.SixCampBase(rs[world], rs[p2], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
						return er
					}
					if _, er = e.SixCampMilitary(rs[world], rs[p2], "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 90}}}); er != nil {
						return er
					}
					home := Get(rs[p2], Key(44147, 1))
					homeCity := cfg.Get("SixCampTile", home).N("city")
					queue := [][]int64{{home}}
					seen := map[int64]bool{home: true}
					for len(queue) > 0 && invasion == nil {
						path := queue[0]
						queue = queue[1:]
						for _, tile := range cfg.Tables["SixCampTile"] {
							tid := tile.N("tid")
							if tile.N("mapType") != 1 || seen[tid] || (tile.N("city") != 0 && tile.N("city") != homeCity) || !sixCampNear(cfg.Get("SixCampTile", path[len(path)-1]), tile) {
								continue
							}
							next := append(append([]int64{}, path...), tid)
							if tid == target {
								invasion = next
								break
							}
							seen[tid] = true
							queue = append(queue, next)
						}
					}
					if invasion == nil {
						return errors.New("no real invasion path")
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				for step := 1; step < len(invasion); step++ {
					err = transact(a, func(rs map[string]*storage.Role) error {
						raw := []any{}
						for _, id := range invasion[:step+1] {
							raw = append(raw, id)
						}
						_, er := e.SixCampMove(rs[world], rs[p2], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": []any{invasion[step-1], invasion[step]}, "homePathList": raw})
						return er
					})
					if err != nil {
						t.Fatal(step, err)
					}
					now = now.Add(time.Minute)
					if er := poll(b, p1, false); er != nil {
						t.Fatal(step, er)
					}
				}
				defeated, er := c.LoadOrCreate(p1, makers[p1])
				if er != nil {
					t.Fatal(er)
				}
				winner, er := c.LoadOrCreate(p2, makers[p2])
				if er != nil {
					t.Fatal(er)
				}
				if Get(defeated, Key(19147, 1)) != 0 || Get(defeated, Key(44147, 1)) != route[0] || Get(winner, Key(19147, 1)) <= 0 || Get(winner, Key(38147, target)) != 2 {
					t.Fatal("real invasion failed to consume defender/restore home/capture", len(invasion), Get(defeated, Key(19147, 1)), Get(winner, Key(19147, 1)))
				}
				battleWorld, er := c.LoadOrCreate(world, makers[world])
				if er != nil {
					t.Fatal(er)
				}
				notices, er := SixCampCapturePushes(battleWorld, defeated.ID, 1, world)
				if er != nil {
					t.Fatal(er)
				}
				foundDuel, foundLoss := false, false
				for _, notice := range notices {
					_, payload, er := notice.Refresh(battleWorld)
					if er != nil {
						t.Fatal(er)
					}
					row := payload.(map[string]any)["broadList"].([]any)[0].(map[string]any)
					if row["broadType"] == 5 && row["playerId"] == winner.ID && row["targetPlayerId"] == defeated.ID {
						foundDuel = true
					}
					if row["broadType"] == 4 && row["tile"] == target {
						foundLoss = true
					}
				}
				if !foundDuel || !foundLoss {
					t.Fatal("missing durable real duel or loss", foundDuel, foundLoss)
				}
				err = transact(a, func(rs map[string]*storage.Role) error {
					raw := []any{}
					for _, id := range invasion[:len(invasion)-1] {
						raw = append(raw, id)
					}
					if _, er := e.SixCampMove(rs[world], rs[p2], "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": []any{target, invasion[len(invasion)-2]}, "homePathList": raw}); er != nil {
						return er
					}
					u, er := ReadUnions(rs[world])
					if er != nil {
						return er
					}
					delete(u.Guilds[72].Members, rs[p2].ID)
					return writePrivate(rs[world], "unions", u)
				})
				if err != nil {
					t.Fatal(err)
				}
				now = now.Add(time.Hour)
				_, er = a.TransactionMany(map[string]func() *storage.Role{world: makers[world], p1: makers[p1]}, func(rs map[string]*storage.Role) error { return e.SixCampGroupClock(rs[world], rs[p1], nil) })
				if er != nil {
					t.Fatal("departed unowned march blocked remaining group", er)
				}
			}
		})
	}
}
