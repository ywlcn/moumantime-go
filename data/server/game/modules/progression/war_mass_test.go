package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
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

func TestWarMassRegisteredNativeWireLifecycle(t *testing.T) {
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
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	m.registerWarMass(reg, world)
	m.registerUnionShareGift(reg, world)
	sessions := map[string]*message.Session{}
	for _, acc := range []string{p1, p2} {
		sessions[acc] = &message.Session{Account: acc, RoleID: roles[acc].ID, Authenticated: true}
	}
	wires := map[string]string{}
	save := func(key string, v any) {
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		wires[key] = base64.StdEncoding.EncodeToString(raw)
	}
	initialSnapshot, err := roles[p1].Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("initial", initialSnapshot)
	call := func(key, acc, module, op string, args any, want bool) message.Result {
		out, er := reg.Dispatch(sessions[acc], proto.Request{Sequence: 19, Module: module, Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out.Response, er)
		}
		if want {
			save(key, out.Response)
			if key == "summon0" || key == "ping" {
				save(key+"Pushes", out.Pushes)
			}
		}
		return out
	}
	call("bad", p1, "warGrab", "begin", map[string]any{"massId": "1"}, false)
	setGate := func(level int64, includeFifth bool) {
		_, er := store.Transaction(world, inits[world], func(shared *storage.Role) error {
			u, er := gameplay.ReadUnions(shared)
			if er != nil {
				return er
			}
			u.Guilds[1].Level = level
			fifth := roles[prefix+"-5"]
			if includeFifth {
				u.Guilds[1].Members[fifth.ID] = gameplay.UnionMember{ID: fifth.ID, Account: fifth.Account}
			} else {
				delete(u.Guilds[1].Members, fifth.ID)
			}
			raw, er := json.Marshal(u)
			if er != nil {
				return er
			}
			shared.Data["unions"] = raw
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	setGate(2, true)
	call("lowLevel", p1, "war", "enter", nil, false)
	setGate(3, false)
	call("fewMembers", p1, "war", "enter", nil, false)
	call("fewDiscovery", p1, "warGrab", "getEventList", nil, false)
	// Cleanup still runs when eligibility drops; it cannot create a new event.
	call("cleanupBelowGate", p1, "war", "ping", map[string]any{"cityList": []any{int64(1001)}}, true)
	setGate(3, true)
	qualified := call("qualified", p1, "war", "enter", nil, true)
	if len(qualified.Response.Data.(map[string]any)["teamList"].([]any)) != 4 {
		t.Fatal("native search requires all four kinds, including locked")
	}
	now = now.Add(time.Hour)
	for i, acc := range []string{p1, p2} {
		call(fmt.Sprintf("summon%d", i), acc, "war", "summon", map[string]any{"summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}}, true)
	}
	list := call("events", p1, "warGrab", "getEventList", nil, true).Response.Data.(map[string]any)["massInfoList"].([]any)
	if len(list) != 1 {
		t.Fatal("event unavailable", list)
	}
	room := list[0].(map[string]any)
	id := room["massId"].(int64)
	city := room["eventCityTid"].(int64)
	call("begin", p1, "warGrab", "begin", map[string]any{"massId": id, "timeIdx": int64(0), "soldier": int64(1), "count": int64(1000), "pathList": []any{city}}, true)
	call("invite", p1, "warGrab", "invite", map[string]any{"massId": id, "roleIdL": []any{roles[p2].ID}}, true)
	call("delInvite", p2, "warGrab", "delInvite", map[string]any{"massId": id}, true)
	call("join", p2, "warGrab", "join", map[string]any{"massId": id, "soldier": int64(1), "count": int64(1000), "pathList": []any{city}}, true)
	call("members", p1, "warGrab", "getMemInfoList", map[string]any{"massIds": []any{id}}, true)
	call("enter", p1, "war", "enter", nil, true)
	ctx.Drain(sessions[p1])
	ctx.Drain(sessions[p2])
	now = now.Add(301 * time.Second)
	call("ping", p1, "war", "ping", map[string]any{"cityList": []any{city}}, true)
	// A delayed older update must not resurrect a room after settlement.
	ctx.Enqueue(p1, proto.Push{Sequence: -3, OpCode: 80090253, Data: &gameplay.WarMassPush{World: world, MassID: id}})
	pushes := ctx.Drain(sessions[p1])
	for _, push := range pushes {
		if push.OpCode == 80090253 {
			t.Fatal("stale mass notification resurrected room")
		}
		if _, ok := push.Data.(*gameplay.WarMassPush); ok {
			t.Fatal("internal mass marker leaked")
		}
	}
	save("pushes", pushes)
	if len(pushes) == 0 {
		t.Fatal("no real completion pushes")
	}
	final, err := store.LoadOrCreate(p1, inits[p1])
	if err != nil {
		t.Fatal(err)
	}
	snap, err := final.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	save("snapshot", snap)
	if gameplay.Get(final, gameplay.Key(13005, 110299)) != 1 {
		t.Fatal("no leader gift item")
	}
	call("after", p1, "warGrab", "getMassInfoList", nil, true)
	if p := os.Getenv("SHIGUANG_WAR_MASS_WIRE"); p != "" {
		raw, er := json.MarshalIndent(wires, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
