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

func TestWarAutoFinishRegistered(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("mass-wire-%d", time.Now().UnixNano())
	world, p1, p2 := prefix+"-world", prefix+"-1", prefix+"-2"
	inits := map[string]func() *storage.Role{}
	for _, acc := range []string{world, p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
		inits[acc] = func() *storage.Role { return user.Initial(acc) }
	}
	roles, err := store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1: {ID: 1, Level: 5, Leader: rs[p1].ID, Members: map[int64]gameplay.UnionMember{}}}}
		for _, acc := range []string{p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc}
			r.Set(1052, 1)
			r.Set(3061, now.Unix()-8*86400)
			r.Set(gameplay.Key(2004, 5006), true)
			r.Set(gameplay.Key(2004, 2013), true)
			r.Set(gameplay.Key(2004, 5077), true)
			r.Set(gameplay.Key(2021, 1), 101)
			r.Set(gameplay.Key(13005, 101040), 40)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		if rs[world].Data == nil {
			rs[world].Data = map[string]json.RawMessage{}
		}
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		r := rs[p1]
		r.Set(gameplay.Key(90041, 1), gameplay.Get(r, gameplay.Key(37041, 1)))
		r.Set(gameplay.Key(13005, 101040), 0)
		if er := e.StartAssistantTrial(r); er != nil {
			return er
		}
		if er := e.SaveAssistantSwitches(r, []gameplay.AssistantSwitch{{ID: 19, Open: true}}); er != nil {
			return er
		}
		if er := e.Grant(r, gameplay.NewAward(), 110171, 7); er != nil {
			return er
		}
		return e.WarPersonalSync(r, true)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarAutoFinish(reg, world)
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "warGrab", Operation: "autoFinish", Data: map[string]any{}}
	first, er := reg.Dispatch(session, q)
	if er != nil || first.Response.Code != nil {
		t.Fatal(first.Response, er)
	}
	out := first.Response.Data.(*gameplay.WarAutoFinishResult)
	if out.EventCount != 5 || out.CostItemCount != 7 {
		t.Fatalf("result %+v", out)
	}
	again, er := reg.Dispatch(session, q)
	if er != nil || again.Response.Code != nil {
		t.Fatal(again.Response, er)
	}
	bad, er := reg.Dispatch(session, proto.Request{Sequence: 2, Module: "warGrab", Operation: "autoFinish", Data: map[string]any{"forced": true}})
	if er != nil || bad.Response.Code == nil {
		t.Fatal("unexpected fields accepted")
	}
	pushes := ctx.Drain(session)
	raw, er := json.Marshal(map[string]any{"response": first.Response, "pushes": pushes})
	if er != nil {
		t.Fatal(er)
	}
	if er = os.WriteFile("../../../../artifacts/fast-a-candidate/auto-finish-wire.json", raw, 0600); er != nil {
		t.Fatal(er)
	}
}
