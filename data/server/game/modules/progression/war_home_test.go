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

func TestWarHomeRegisteredNativeMoves(t *testing.T) {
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

	capital := gameplay.Get(roles[p1], 25041)
	home := int64(0)
	for _, city := range cfg.Tables["WarCity"] {
		if city.N("map") == gameplay.Get(roles[p1], 71041) && city.N("tid") != capital {
			home = city.N("tid")
			break
		}
	}
	_, err = store.Transaction(p1, inits[p1], func(r *storage.Role) error { r.Set(21041, home); return e.Grant(r, gameplay.NewAward(), 101000, 3000) })
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarHome(reg, world)
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	call := func(op string, args any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: "war", Operation: op, Data: args})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s %+v %v", op, out.Response, er)
		}
		return out
	}
	started := call("moveHome", map[string]any{"tid": capital})
	moving := ctx.Drain(session)
	if len(moving) != 1 || moving[0].OpCode != 80090111 {
		t.Fatal("move notification missing")
	}
	cancelled := call("cancelMoveHome", map[string]any{})
	ctx.Drain(session)
	now = now.Add(5 * time.Second)
	call("moveHome", map[string]any{"tid": capital})
	ctx.Drain(session)
	finished := call("moveHomeFinish", map[string]any{})
	removed := ctx.Drain(session)
	if len(removed) != 1 {
		t.Fatal("move removal missing")
	}
	r, er := store.LoadOrCreate(p1, inits[p1])
	if er != nil || gameplay.Get(r, 21041) != capital || gameplay.Get(r, gameplay.Key(13005, 101000)) != 0 {
		t.Fatal("shortcut actual debit", er)
	}
	if dest := os.Getenv("FAST_A_HOME_WIRE"); dest != "" {
		raw, _ := json.Marshal(map[string]any{"started": started.Response, "cancelled": cancelled.Response, "finished": finished.Response, "moving": moving[0].Data, "removed": removed[0].Data})
		if er = os.WriteFile(dest, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
