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

func TestSixCampTilesActualTroopsConcurrentReopen(t *testing.T) {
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
	registry := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
		m.registerSixCampBase(reg, world)
		m.registerSixCampMilitary(reg, world)
		m.registerSixCampMovement(reg, world)
		m.registerSixCampTiles(reg, world)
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
	peerAccount := acc + "-observer"
	peer, er := a.Transaction(peerAccount, func() *storage.Role { return user.Initial(peerAccount) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 1034), true); return nil })
	if er != nil {
		t.Fatal(er)
	}
	_, er = a.TransactionMany(map[string]func() *storage.Role{world: worldMaker, peerAccount: func() *storage.Role { return user.Initial(peerAccount) }}, func(rs map[string]*storage.Role) error {
		u, err := gameplay.ReadUnions(rs[world])
		if err != nil {
			return err
		}
		u.Guilds[71].Members[peer.ID] = gameplay.UnionMember{ID: peer.ID, Account: peerAccount}
		raw, err := json.Marshal(u)
		if err != nil {
			return err
		}
		rs[world].Data["unions"] = raw
		_, err = e.SixCampBase(rs[world], rs[peerAccount], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1})
		return err
	})
	if er != nil {
		t.Fatal(er)
	}
	var target int64
	from := cfg.Get("SixCampTile", home)
	for _, tile := range cfg.Tables["SixCampTile"] {
		dx, dy := tile.N("x")-from.N("x"), tile.N("y")-from.N("y")
		near := (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (from.N("y")%2 == 0 && dx == -1) || (from.N("y")%2 != 0 && dx == 1)))
		if tile.N("mapType") == 1 && tile.N("city") == from.N("city") && near {
			target = tile.N("tid")
			break
		}
	}
	if target == 0 {
		t.Fatal("no adjacent home tile")
	}
	must("move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{home, target}})
	now = now.Add(time.Minute)
	observer := &message.Session{Account: peerAccount, RoleID: peer.ID, Authenticated: true}
	view, er := rb.Dispatch(observer, proto.Request{Sequence: 3, Module: "sixCamp", Operation: "getTileDetail", Data: args})
	if er != nil || view.Response.Code != nil || len(view.Response.Data.(map[string]any)["defenderList"].([]any)) != 1 {
		t.Fatal("observer query omitted arrived unpolled troop", view, er)
	}
	arrived, er := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if er != nil || gameplay.Get(arrived, gameplay.Key(44147, 1)) != target || gameplay.Get(arrived, gameplay.Key(37147, 1)) != 0 || gameplay.Get(arrived, gameplay.Key(19147, 1)) != 10 {
		t.Fatal("observer did not persist arrival", er)
	}
}
