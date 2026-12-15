package progression

import (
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

func TestWarBoxesRegisteredOpeningAndPeer(t *testing.T) {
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
			r.Set(gameplay.Key(13005, 110299), 1)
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
	m.registerWarBoxes(reg, world)
	m.registerConsumables(reg)
	session := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	peer := &message.Session{Account: p1, RoleID: roles[p1].ID, Authenticated: true}
	call := func(op string, seq int64, args any) message.Result {
		module := "war"
		if op == "useItem" {
			module = "item"
		}
		out, er := reg.Dispatch(session, proto.Request{Sequence: seq, Module: module, Operation: op, Data: args})
		if er != nil || out.Response.Code != nil {
			t.Fatalf("%s: %+v %v", op, out.Response, er)
		}
		return out
	}
	sent := call("useBox", 1, map[string]any{"tid": int64(1)})
	call("useBox", 1, map[string]any{"tid": int64(1)})
	notices := ctx.Drain(session)
	if len(notices) != 1 || notices[0].OpCode != 80090115 {
		t.Fatalf("send/replay notices: %#v", notices)
	}
	packet, er := msgpack.Marshal(notices[0].Data)
	if er != nil {
		t.Fatal(er)
	}
	var decoded map[string]any
	if er = msgpack.Unmarshal(packet, &decoded); er != nil {
		t.Fatal(er)
	}
	if decoded["playerId"] == nil || decoded["sendSec"] == nil || decoded["count"] == nil {
		t.Fatal("native record keys", decoded)
	}
	pending := call("getBoxList", 2, map[string]any{})
	record := call("boxRecord", 3, map[string]any{})
	claim := call("getBox", 4, map[string]any{"tidList": []any{int64(110312)}, "countList": []any{int64(1)}})
	opening := call("useItem", 5, map[string]any{"tid": int64(110312), "count": int64(1), "arg1": []any{}, "arg2": []any{}})
	award := opening.Response.Data.(map[string]any)["award"].(*gameplay.Award)
	for i := 0; i < len(opening.Response.Changed); i += 2 {
		key, _ := message.Integer(opening.Response.Changed[i])
		if key%100000 == 4041 {
			t.Fatal("sender double accumulation")
		}
	}
	saved, er := store.LoadOrCreate(p1, inits[p1])
	if er != nil {
		t.Fatal(er)
	}
	for i, id := range award.IDs {
		if gameplay.Get(saved, gameplay.Key(4041, id/100000)) != award.Counts[i] {
			t.Fatal("opening history not durable")
		}
	}
	peerDT, er := ctx.PollChanges(peer)
	if er != nil {
		t.Fatal(er)
	}
	found := false
	for i := 0; i < len(peerDT); i += 2 {
		key, _ := message.Integer(peerDT[i])
		if key%100000 == 4041 {
			found = true
		}
	}
	if !found {
		t.Fatal("peer history missing")
	}
	before, _ := json.Marshal(saved.Attributes)
	denied, er := reg.Dispatch(session, proto.Request{Sequence: 6, Module: "item", Operation: "useItem", Data: map[string]any{"tid": int64(110312), "count": int64(1), "arg1": []any{}, "arg2": []any{}}})
	if er != nil || denied.Response.Code == nil {
		t.Fatal("empty box opening accepted", er)
	}
	saved, er = store.LoadOrCreate(p1, inits[p1])
	after, _ := json.Marshal(saved.Attributes)
	if string(before) != string(after) {
		t.Fatal("failed opening changed assets/history")
	}
	if dest := os.Getenv("FAST_A_BOX_WIRE"); dest != "" {
		raw, _ := json.Marshal(map[string]any{"sent": sent.Response, "pending": pending.Response, "record": record.Response, "claim": claim.Response, "opening": opening.Response, "peer": peerDT})
		if er = os.WriteFile(dest, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
