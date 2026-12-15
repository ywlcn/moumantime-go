package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSeaTreasureRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r, err := store.LoadOrCreate("sea-route", func() *storage.Role {
		r := user.Initial("sea-route")
		r.Set(5001, 99)
		r.Set(gameplay.Key(2004, 8028), 1)
		return r
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e}}).registerSeaTreasure(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, data any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "seaTreasure", Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	if call("enter", map[string]any{"activityId": int64(832)}).Response.Code != nil {
		t.Fatal("enter rejected")
	}
	for _, op := range []string{"enter", "explore", "oneKeyExplore", "selectBigReward"} {
		for _, bad := range []any{nil, map[string]any{"activityId": 831}, map[string]any{"activityId": 832, "extra": true}} {
			if call(op, bad).Response.Code == nil {
				t.Fatal("bad payload accepted", op)
			}
		}
	}
	if call("selectBigReward", map[string]any{"activityId": 832, "bigRewardSelects": []any{map[string]any{"roundCfgId": 1, "slotIndex": 0, "itemIndex": 0}, map[string]any{"roundCfgId": 1, "slotIndex": 1, "itemIndex": 1}}}).Response.Code != nil {
		t.Fatal("select rejected")
	}
	for _, op := range []string{"explore", "oneKeyExplore"} {
		if call(op, map[string]any{"activityId": 832}).Response.Code == nil {
			t.Fatal("unfunded/locked accepted")
		}
	}
	s.Authenticated = false
	if call("enter", map[string]any{"activityId": 832}).Response.Code == nil {
		t.Fatal("unauthenticated accepted")
	}
}

func TestSeaTreasureNaturalUnlockAndMall(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r, err := store.LoadOrCreate("sea-natural", func() *storage.Role { r := user.Initial("sea-natural"); r.Set(5001, 12); return r })
	if err != nil {
		t.Fatal(err)
	}
	r, err = store.Transaction(r.Account, nil, func(p *storage.Role) error { return e.Sync(p) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(2004, 8028)) != 1 {
		t.Fatal("real unlock conditions did not open 8028")
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e}}
	m.registerSeaTreasure(reg)
	m.registerActivityFramework(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(mod, op string, data any) message.Result {
		t.Helper()
		seq++
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: data})
		if err != nil || out.Response.Code != nil {
			t.Fatalf("%s.%s rejected: %+v %v", mod, op, out.Response, err)
		}
		return out
	}
	call("seaTreasure", "enter", map[string]any{"activityId": 832})
	call("activity", "buyMall", map[string]any{"activityId": 832, "mallId": 2, "count": 1})
	call("seaTreasure", "selectBigReward", map[string]any{"activityId": 832, "bigRewardSelects": []any{map[string]any{"roundCfgId": 1, "slotIndex": 0, "itemIndex": 0}, map[string]any{"roundCfgId": 1, "slotIndex": 1, "itemIndex": 1}}})
	for i := 0; i < 3; i++ {
		call("seaTreasure", "explore", map[string]any{"activityId": 832})
	}
	now = now.Add(24 * time.Hour)
	call("activity", "buyMall", map[string]any{"activityId": 832, "mallId": 2, "count": 1})
	for i := 0; i < 2; i++ {
		call("seaTreasure", "explore", map[string]any{"activityId": 832})
	}
	r, err = store.Transaction(r.Account, nil, func(p *storage.Role) error {
		if gameplay.Get(p, gameplay.Key(1328, 832)) != 5 {
			t.Fatal("real exploration count")
		}
		return e.SeaTreasureSetting(p, gameplay.Key(3328, 832), 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	// The same live connection rotates its expiring nonce but rejects old sequence
	// numbers before assigning the new identity to a mutation.
	old := seq
	now = now.Add(11 * 24 * time.Hour)
	out, err := reg.Dispatch(s, proto.Request{Sequence: old, Module: "seaTreasure", Operation: "explore", Data: map[string]any{"activityId": 832}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("expired live-session request replay accepted", err)
	}
	call("seaTreasure", "enter", map[string]any{"activityId": 832})
	call("activity", "buyMall", map[string]any{"activityId": 832, "mallId": 2, "count": 1})
	call("seaTreasure", "explore", map[string]any{"activityId": 832})
}
