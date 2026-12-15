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

	"sync"
	"testing"
	"time"
)

func TestSixCampPeakTilesActualTroopsConcurrentReopen(t *testing.T) {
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
	acc := fmt.Sprintf("six-camp-peak-tiles-%d", time.Now().UnixNano())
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
		copySession := *session
		return reg.Dispatch(&copySession, proto.Request{Sequence: 1, Module: "sixCamp", Operation: op, Data: args})
	}
	must := func(op string, args any) message.Result {
		out, er := call(ra, op, args)
		if er != nil || out.Response.Code != nil {
			t.Fatal(op, er, out)
		}
		return out
	}
	must("enter", map[string]any{"activityId": 815, "floorId": 10000, "groupId": 1})
	must("syncPower", map[string]any{"activityId": 815})
	now = now.Add(10 * time.Minute)
	must("summon", map[string]any{"activityId": 815, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}})
	actor, err = a.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil {
		t.Fatal(err)
	}
	dt, er := e.SixCampPeakAttributes(actor)
	if er != nil {
		t.Fatal(er)
	}
	var home int64
	for i := 0; i < len(dt); i += 2 {
		if fmt.Sprint(dt[i]) == "144147" {
			home = gameconfig.Number(dt[i+1])
		}
	}
	args := map[string]any{"activityId": 815, "tileTid": home}
	_, err = a.TransactionMany(map[string]func() *storage.Role{world: worldMaker, acc: func() *storage.Role { return user.Initial(acc) }}, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampPeakTileQuery(rs[world], rs[acc], nil, "getTileDetail", gameconfig.Row(args)); er != nil {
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
	var mapState gameplay.SixCampPeakMapState
	if er = json.Unmarshal(rolled.Data["six-camp-peak:map"], &mapState); er != nil || len(mapState.Tiles) != 0 {
		t.Fatal("rollback leaked tiles", er)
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
	count := must("tileTeamCount", map[string]any{"activityId": 815, "tileList": []any{home}}).Response.Data
	for _, bad := range []any{map[string]any{"activityId": 815, "tileTid": 999999}, map[string]any{"activityId": 815, "tileTid": 1.2}, map[string]any{"activityId": 815, "tileTid": home, "x": 1}} {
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
	if p := os.Getenv("SIX_PEAK_TILES_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"detail": detail, "count": count, "home": home}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
