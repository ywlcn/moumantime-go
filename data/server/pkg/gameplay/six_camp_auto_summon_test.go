package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampAutoSummonOfflineMatchesPolling(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	results := [][2]int64{}
	for _, poll := range []bool{false, true} {
		now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
		e := &Engine{Config: cfg, Now: func() time.Time { return now }}
		r := &storage.Role{ID: 1001, Account: "isolated-auto", Attributes: map[string]any{}}
		world := &storage.Role{ID: 1002, Account: "isolated-auto-world", Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if err = writePrivate(world, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}}}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampBase(world, r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampMilitary(world, r, "syncPower", gameconfig.Row{"activityId": 812}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampAutoSummon(world, r, 812, 1, true); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 1200; i++ {
			now = now.Add(time.Minute)
			if poll {
				if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
			t.Fatal(err)
		}
		results = append(results, [2]int64{Get(r, Key(19147, 1)), Get(r, 21147)})
		home := Get(r, Key(44147, 1))
		queue := [][]int64{{home}}
		seen := map[int64]bool{home: true}
		var route []int64
		for len(queue) > 0 && route == nil {
			path := queue[0]
			queue = queue[1:]
			for _, tile := range cfg.Tables["SixCampTile"] {
				id := tile.N("tid")
				if tile.N("mapType") != 1 || seen[id] || !sixCampNear(cfg.Get("SixCampTile", path[len(path)-1]), tile) {
					continue
				}
				next := append(append([]int64{}, path...), id)
				if Get(r, Key(38147, id)) == Get(r, 26147) {
					seen[id] = true
					queue = append(queue, next)
				} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
					route = next
					break
				}
			}
		}
		if route == nil {
			t.Fatal("no actual target")
		}
		raw := []any{}
		for _, id := range route {
			raw = append(raw, id)
		}
		if _, err = e.SixCampMove(world, r, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw}); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Minute)
		if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(19147, 1)) != 98 {
			t.Fatal("away army was automatically replenished", Get(r, Key(19147, 1)))
		}
		delete(r.Data, "six-camp:automatic-goals") // Upgrade a real, already arrived pre-feature army.
		if _, err = e.SixCampAutoMove(world, r, 812, 1, true); err != nil {
			t.Fatal(err)
		}
		reverse := []any{}
		for i := len(route) - 1; i >= 0; i-- {
			reverse = append(reverse, route[i])
		}
		if _, err = e.SixCampMove(world, r, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": reverse, "homePathList": []any{home}}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 120; i++ {
			now = now.Add(time.Second)
			if poll {
				if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(44147, 1)) != route[len(route)-1] || Get(r, Key(19147, 1)) != 100 || Get(r, Key(37147, 1)) != 0 {
			t.Fatal("actual return did not refill and repeat march", Get(r, Key(44147, 1)), Get(r, Key(19147, 1)))
		}
		// Focused authorization boundary fixture: this is not an actual home-city conquest.
		homeTile, homeState, homeKey, er := e.sixCampTileState(world, r, home)
		if er != nil {
			t.Fatal(er)
		}
		homeTile.Camp = 2
		if er = writePrivate(world, homeKey, homeState); er != nil {
			t.Fatal(er)
		}
		reserveBefore, armyBefore := Get(r, 21147), Get(r, Key(19147, 1))
		if _, er = e.SixCampAutoMove(world, r, 812, 1, false); er != nil {
			t.Fatal("occupied home prevented disabling auto march", er)
		}
		if Get(r, Key(32147, 1)) != 0 || Get(r, Key(31147, 1)) == 0 || Get(r, 21147) != reserveBefore || Get(r, Key(19147, 1)) != armyBefore {
			t.Fatal("disabling march changed recruitment or assets")
		}
		if _, err = e.SixCampAutoSummon(world, r, 812, 1, false); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(31147, 1)) != 0 {
			t.Fatal("disable did not persist")
		}
	}
	if results[0] != results[1] || results[0] != [2]int64{100, 1000} {
		t.Fatal("offline reserve overflow differs from polling", results)
	}
}

func TestSixCampAutoMoveWaitsForActualNextMinute(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	results := [][2]int64{}
	for _, poll := range []bool{false, true} {
		now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
		e := &Engine{Config: cfg, Now: func() time.Time { return now }}
		r := &storage.Role{ID: 1001, Account: "isolated-auto", Attributes: map[string]any{}}
		world := &storage.Role{ID: 1002, Account: "isolated-auto-world", Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		if err = writePrivate(world, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}}}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampBase(world, r, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampMilitary(world, r, "syncPower", gameconfig.Row{"activityId": 812}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampAutoSummon(world, r, 812, 1, true); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			now = now.Add(time.Minute)
			if poll {
				if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
			t.Fatal(err)
		}
		results = append(results, [2]int64{Get(r, Key(19147, 1)), Get(r, 21147)})
		home := Get(r, Key(44147, 1))
		queue := [][]int64{{home}}
		seen := map[int64]bool{home: true}
		var route []int64
		for len(queue) > 0 && route == nil {
			path := queue[0]
			queue = queue[1:]
			for _, tile := range cfg.Tables["SixCampTile"] {
				id := tile.N("tid")
				if tile.N("mapType") != 1 || seen[id] || !sixCampNear(cfg.Get("SixCampTile", path[len(path)-1]), tile) {
					continue
				}
				next := append(append([]int64{}, path...), id)
				if Get(r, Key(38147, id)) == Get(r, 26147) {
					seen[id] = true
					queue = append(queue, next)
				} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
					route = next
					break
				}
			}
		}
		if route == nil {
			t.Fatal("no actual target")
		}
		raw := []any{}
		for _, id := range route {
			raw = append(raw, id)
		}
		if _, err = e.SixCampMove(world, r, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.SixCampAutoMove(world, r, 812, 1, true); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 120; i++ {
			now = now.Add(time.Second)
			if poll {
				if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = e.SixCampGroupClock(world, r, []*storage.Role{r}); err != nil {
			t.Fatal(err)
		}
		if Get(r, Key(44147, 1)) != route[len(route)-1] || Get(r, Key(19147, 1)) != 1 || Get(r, 21147) != 1 {
			t.Fatal("next-minute reserve departure mismatch", poll, Get(r, Key(44147, 1)), Get(r, Key(19147, 1)), Get(r, 21147))
		}
	}
	if results[0] != results[1] || results[0] != [2]int64{2, 0} {
		t.Fatal(results)
	}
}
