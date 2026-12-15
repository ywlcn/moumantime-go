package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSixCampMilitaryRegisteredCommands(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var s *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		s, err = storage.OpenConfig(p)
	} else {
		s, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stamp := time.Now().UnixNano()
	acc := fmt.Sprintf("six-camp-military-adapter-%d", stamp)
	world := acc + "-world"
	actor, err := s.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1034), true)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Transaction(world, func() *storage.Role {
		return &storage.Role{ID: actor.ID + 100, Account: world, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Name: "实际联盟", Flag: 1, Leader: actor.ID, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: acc}}}}}
		raw, er := json.Marshal(u)
		r.Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, raw := range e.ActivityMain(actor) {
		v := raw.(map[string]any)
		if gameconfig.Number(v["activityId"]) == gameplay.SixCampActivityID {
			found = true
		}
	}
	if !found {
		t.Fatal("login main omitted six camp")
	}
	if _, err = e.ActivityDetail(actor, gameplay.SixCampActivityID); err != nil {
		t.Fatal("detail dispatch failed", err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	call := func(op string, data any) message.Result {
		t.Helper()
		out, er := reg.Dispatch(session, proto.Request{Sequence: 4, Module: "sixCamp", Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	for _, data := range []any{nil, map[string]any{"activityId": 812.5}, map[string]any{"activityId": int64(813)}, map[string]any{"activityId": int64(812), "extra": 1}} {
		if call("playerBaseData", data).Response.Code == nil {
			t.Fatal("invalid input accepted", data)
		}
	}
	base := call("playerBaseData", map[string]any{"activityId": int64(812)})
	if base.Response.Code != nil {
		t.Fatal(base)
	}
	args := map[string]any{"activityId": int64(812), "floorId": int64(10000), "groupId": int64(1)}
	if call("ping", args).Response.Code == nil {
		t.Fatal("ping without actual subscription")
	}
	if call("getGroupList", args).Response.Code != nil {
		t.Fatal("group missing")
	}
	entered := call("enter", args)
	if entered.Response.Code != nil || len(entered.Response.Changed) == 0 {
		t.Fatal("enter did not change role", entered)
	}
	if call("ping", args).Response.Code != nil {
		t.Fatal("valid subscription failed")
	}
	for _, bad := range []any{[]any{map[string]any{"soldierType": 1, "count": 1.5}}, []any{map[string]any{"soldierType": 1, "count": -1}}, []any{map[string]any{"soldierType": 1, "count": 1, "x": 2}}} {
		if call("summon", map[string]any{"activityId": 812, "summonList": bad}).Response.Code == nil {
			t.Fatal("malformed summon accepted")
		}
	}
	if out := call("syncPower", map[string]any{"activityId": 812}); out.Response.Code != nil || len(out.Response.Changed) == 0 {
		t.Fatal("sync failed", out)
	}
	now = now.Add(10 * time.Minute)
	summon := map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}}
	if out := call("summon", summon); out.Response.Code != nil || len(out.Response.Changed) == 0 {
		t.Fatal("summon failed", out)
	}
	if out := call("summon", summon); out.Response.Code == nil {
		t.Fatal("double spend accepted")
	}
	session.RoleID++
	if call("enter", args).Response.Code == nil {
		t.Fatal("stale session owner accepted")
	}
}
