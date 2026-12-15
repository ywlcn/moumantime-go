package progression

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"

	"testing"
	"time"
)

func TestSixCampNativePushMultiSessionArmies(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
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
	acc := fmt.Sprintf("six-camp-tiles-%d", time.Now().UnixNano())
	world := acc + "-world"
	actor, err := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1034), true)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	worldMaker := func() *storage.Role {
		return &storage.Role{ID: actor.ID + 100, Account: world, Attributes: map[string]any{}}
	}
	_, err = a.Transaction(world, worldMaker, func(r *storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Leader: actor.ID, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: acc}}}}}
		raw, er := json.Marshal(u)
		r.Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	contexts := map[*message.Registry]*message.Context{}
	registry := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
		contexts[reg] = ctx
		m := &Module{Context: ctx}
		m.registerSixCampBase(reg, world)
		m.registerSixCampMilitary(reg, world)
		m.registerSixCampMovement(reg, world)
		m.registerSixCampTiles(reg, world)
		m.registerSixCampBattle(reg, world)

		return reg
	}
	ra, rb := registry(a), registry(b)
	session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, args any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "sixCamp", Operation: op, Data: args})
	}
	must := func(op string, args any) message.Result {
		out, er := call(ra, op, args)
		if er != nil || out.Response.Code != nil {
			t.Fatal(op, er, out)
		}
		return out
	}
	must("enter", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	must("syncPower", map[string]any{"activityId": 812})
	now = now.Add(10 * time.Minute)
	must("summon", map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}})
	actor, err = a.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil {
		t.Fatal(err)
	}
	home := gameplay.Get(actor, gameplay.Key(44147, 1))
	args := map[string]any{"activityId": 812, "tileTid": home}
	_, err = a.TransactionMany(map[string]func() *storage.Role{world: worldMaker, acc: func() *storage.Role { return user.Initial(acc) }}, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampTileQuery(rs[world], rs[acc], nil, "getTileDetail", gameconfig.Row(args)); er != nil {
			return er
		}
		return errors.New("abort tile initialization")
	})
	if err == nil {
		t.Fatal("tile rollback did not abort")
	}
	rolled, er := b.LoadOrCreate(world, worldMaker)
	if er != nil {
		t.Fatal(er)
	}
	for key := range rolled.Data {
		if strings.HasPrefix(key, "six-camp:tiles:") {
			t.Fatal("rolled back NPC initialization leaked")
		}
	}
	detail := must("getTileDetail", args).Response.Data.(map[string]any)
	if len(detail["defenderList"].([]any)) != 1 || gameconfig.Number(detail["defenderCount"]) < 10 {
		t.Fatal("real garrison missing", detail)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "getTileInfo", args)
			if er != nil || out.Response.Code != nil {
				t.Error(er, out)
			}
		}(i)
	}
	wg.Wait()
	count := must("tileTeamCount", map[string]any{"activityId": 812, "tileList": []any{home}}).Response.Data
	for _, bad := range []any{map[string]any{"activityId": 812, "tileTid": 999999}, map[string]any{"activityId": 812, "tileTid": 1.2}, map[string]any{"activityId": 812, "tileTid": home, "x": 1}} {
		out, er := call(ra, "getTileInfo", bad)
		if er != nil || out.Response.Code == nil {
			t.Fatal("bad tile accepted", out, er)
		}
	}
	c := open()
	defer c.Close()
	reopened, er := call(registry(c), "getTileDetail", args)
	if er != nil || reopened.Response.Code != nil {
		t.Fatal(er, reopened)
	}
	x, _ := json.Marshal(detail)
	y, _ := json.Marshal(reopened.Response.Data)
	if string(x) != string(y) {
		t.Fatal("reopen regenerated tile state")
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_TILE_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"detail": detail, "count": count, "home": home}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	var route []int64
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 && route == nil {
		path := queue[0]
		queue = queue[1:]
		from := cfg.Get("SixCampTile", path[len(path)-1])
		for _, tile := range cfg.Tables["SixCampTile"] {
			tid := tile.N("tid")
			dx, dy := tile.N("x")-from.N("x"), tile.N("y")-from.N("y")
			near := (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (from.N("y")%2 == 0 && dx == -1) || (from.N("y")%2 != 0 && dx == 1)))
			if tile.N("mapType") != 1 || seen[tid] || !near {
				continue
			}
			next := append(append([]int64{}, path...), tid)
			if gameplay.Get(actor, gameplay.Key(38147, tid)) == gameplay.Get(actor, 26147) {
				seen[tid] = true
				queue = append(queue, next)
			} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
				route = next
				break
			}
		}
	}
	if route == nil {
		t.Fatal("no actual attack route")
	}
	raw := []any{}
	for _, id := range route {
		raw = append(raw, id)
	}
	observerAccount := acc + "-observer"
	observerRole, er := a.Transaction(observerAccount, func() *storage.Role { return user.Initial(observerAccount) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1034), true)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	_, er = a.Transaction(world, worldMaker, func(r *storage.Role) error {
		u, er := gameplay.ReadUnions(r)
		if er != nil {
			return er
		}
		u.Guilds[71].Members[observerRole.ID] = gameplay.UnionMember{ID: observerRole.ID, Account: observerAccount}
		raw, er := json.Marshal(u)
		r.Data["unions"] = raw
		return er
	})
	if er != nil {
		t.Fatal(er)
	}
	observerSession := &message.Session{Account: observerAccount, RoleID: observerRole.ID, Authenticated: true}
	observed, er := ra.Dispatch(observerSession, proto.Request{Sequence: 10, Module: "sixCamp", Operation: "enter", Data: map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1}})
	if er != nil || observed.Response.Code != nil {
		t.Fatal("observer entry", er, observed)
	}
	observerCall := func(op string, args any) message.Result {
		out, er := ra.Dispatch(observerSession, proto.Request{Sequence: 12, Module: "sixCamp", Operation: op, Data: args})
		if er != nil || out.Response.Code != nil {
			t.Fatal(op, er, out)
		}
		return out
	}
	observerCall("syncPower", map[string]any{"activityId": 812})
	now = now.Add(10 * time.Minute)
	observerCall("summon", map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}})
	moving := must("move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw})
	now = now.Add(5 * time.Second)
	observerCall("move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw})
	movingPushes := contexts[ra].Drain(observerSession)
	now = now.Add(time.Hour)
	settled := must("ping", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	target := route[len(route)-1]
	battle := must("fight", map[string]any{"activityId": 812, "tileTid": target})
	updated, er := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if er != nil || gameplay.Get(updated, gameplay.Key(19147, 1)) >= 10 || gameplay.Get(updated, gameplay.Key(13005, 139002)) <= 0 || gameplay.Get(updated, gameplay.Key(38147, target)) != 1 {
		t.Fatal("registered battle did not settle", er)
	}
	if len(settled.Response.Changed) == 0 {
		t.Fatal("battle lacks native changed state")
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_BATTLE_ADAPTER_FIXTURE"); p != "" {
		activityDetail, er := e.SixCampDetail(updated, 812)
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"activityDetail": activityDetail, "moving": moving.Response.Data, "frame": battle.Response.Data, "changed": settled.Response.Changed, "target": target, "route": route}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	arrivalPushes := contexts[ra].Drain(observerSession)
	countMoving, countIdle, mapChanged := map[int64]bool{}, map[int64]bool{}, false
	for _, push := range movingPushes {
		if push.OpCode == 10230002 {
			for _, raw := range push.Data.(map[string]any)["changeSoldierList"].([]any) {
				info := raw.(gameplay.SixCampPathInfo)
				if info.ArriveMs == 0 || len(info.PathList) == 0 {
					t.Fatal("moving envelope lost path")
				}
				countMoving[info.PlayerID] = true
			}
		}
	}
	for _, push := range arrivalPushes {
		if push.OpCode == 10230002 {
			for _, raw := range push.Data.(map[string]any)["changeSoldierList"].([]any) {
				info := raw.(gameplay.SixCampPathInfo)
				if info.ArriveMs != 0 || len(info.PathList) != 0 || info.CurTile != target {
					t.Fatal("arrival envelope stale", info)
				}
				countIdle[info.PlayerID] = true
			}
		} else if push.OpCode == 10230001 {
			for _, raw := range push.Data.(map[string]any)["changeTileList"].([]any) {
				row := raw.(map[string]any)
				if gameconfig.Number(row["tileTid"]) == target && gameconfig.Number(row["newCamp"]) == 1 {
					mapChanged = true
				}
			}
		}
	}
	if len(countMoving) != 2 || len(countIdle) != 2 || !mapChanged {
		t.Fatal("native envelope missing group armies or ownership", countMoving, countIdle, mapChanged)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_PUSH_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"movingPushes": movingPushes, "arrivalPushes": arrivalPushes, "target": target, "home": home, "actorID": actor.ID, "observerID": observerRole.ID}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
