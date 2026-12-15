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

func TestWarOrdersRegisteredAndPeerRefresh(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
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
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		g := u.Guilds[1]
		v := g.Members[rs[p1].ID]
		v.Job = 1
		g.Members[v.ID] = v
		raw, _ := json.Marshal(u)
		rs[world].Data["unions"] = raw
		_, er = e.WarCommandCommand(rs[world], rs[p1], rs, "appointCommander", gameconfig.Row{"roleId": rs[p1].ID, "up": true})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarOrders(reg, world)
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	peer := &message.Session{Account: p2, RoleID: roles[p2].ID, Authenticated: true}
	seq := int64(1)
	call := func(op string, data any) message.Result {
		t.Helper()
		v, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "war", Operation: op, Data: data})
		seq++
		if er != nil || v.Response.Code != nil {
			t.Fatalf("%s %+v %v", op, v.Response, er)
		}
		return v
	}
	pre := call("declare", map[string]any{"startCity": int64(2001), "targetCity": int64(2001)})
	cancel := call("cancelPreDeclare", map[string]any{"cityTid": int64(2001)})
	stale := ctx.Drain(peer)
	for _, p := range stale {
		if p.OpCode == 80090106 {
			for _, raw := range p.Data.([]any) {
				if raw.(map[string]any)["startTime"] != int64(0) {
					t.Fatal("peer replay revived cancelled car")
				}
			}
		}
	}
	now = now.Add(4 * time.Hour)
	active := call("declare", map[string]any{"startCity": int64(2001), "targetCity": int64(2001)})
	cars := ctx.Drain(session)
	auto := call("autoFight", map[string]any{"soldierType": int64(1), "autoFight": true})
	def := call("autoDefend", map[string]any{"soldierType": int64(1), "autoDefend": true})
	bad, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "war", Operation: "autoFight", Data: map[string]any{"soldierType": int64(1), "autoFight": "true"}})
	if er != nil || bad.Response.Code == nil {
		t.Fatal("malformed bool accepted")
	}
	saved, er := store.LoadOrCreate(p1, inits[p1])
	if er != nil || gameplay.Get(saved, gameplay.Key(20041, 1)) != 1 || gameplay.Get(saved, gameplay.Key(33041, 1)) != 1 {
		t.Fatal("auto switches missing")
	}
	raw, er := json.Marshal(map[string]any{"pre": pre.Response, "cancel": cancel.Response, "active": active.Response, "cars": cars, "auto": auto.Response, "defend": def.Response})
	if er != nil {
		t.Fatal(er)
	}
	if er = os.WriteFile("../../../../artifacts/fast-a-candidate/orders-wire.json", raw, 0600); er != nil {
		t.Fatal(er)
	}
}
