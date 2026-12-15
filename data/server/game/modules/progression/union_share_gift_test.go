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

func TestUnionShareGiftCandidateAdapterStrictOwnershipAndChanged(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
		store, err = storage.OpenConfig(path)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stamp := time.Now().UnixNano()
	account := fmt.Sprintf("gift-adapter-%d", stamp)
	world := account + "-world"
	actor, err := store.Transaction(account, func() *storage.Role { r := user.Initial(account); r.ID = stamp%1000000000000 + 1000000; return r }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5006), true)
		r.Set(gameplay.Key(2004, 5077), true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Transaction(world, func() *storage.Role {
		return &storage.Role{Account: world, ID: actor.ID + 1, Attributes: map[string]any{}}
	}, func(w *storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: actor.Account}}}}}
		g := &gameplay.UnionShareLedger{LastID: 1, Entries: map[int64]*gameplay.UnionShareEntry{1: {ID: 1, UnionID: 71, SenderID: actor.ID, SendTime: now.UnixMilli(), ExpireTime: now.Add(time.Hour).UnixMilli(), Eligible: map[int64]bool{actor.ID: true}, Receipts: []gameplay.UnionShareReceipt{}}}}
		a, _ := json.Marshal(u)
		b, _ := json.Marshal(g)
		w.Data = map[string]json.RawMessage{"unions": a, "war:share-gifts": b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerUnionShareGift(reg, world)
	reg.DrainPushes = m.Context.Drain
	session := &message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}
	peer := &message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}
	call := func(op string, data any) message.Result {
		r, er := reg.Dispatch(session, proto.Request{Sequence: 7, Module: "unionShareGift", Operation: op, Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	for _, data := range []any{nil, map[string]any{"unionId": 71.5}, map[string]any{"unionId": int64(71), "unexpected": true}, map[string]any{"unionId": int64(72)}} {
		if call("login", data).Response.Code == nil {
			t.Fatal("invalid query accepted", data)
		}
	}
	if call("login", map[string]any{"unionId": int64(71)}).Response.Code != nil {
		t.Fatal("real query refused")
	}
	// A delayed creation notification must refresh after a subsequent claim,
	// rather than restoring its previous selfState=0 on either session.
	m.Context.Enqueue(actor.Account, proto.Push{Sequence: -3, OpCode: 611951, Data: &gameplay.UnionSharePush{World: world, GiftID: 1, FullView: true}})
	result := call("receive", map[string]any{"unionId": int64(71), "giftId": int64(1)})
	if result.Response.Code != nil || len(result.Response.Changed) == 0 {
		t.Fatal("claim response or changed attrs missing")
	}
	check := func(pushes []proto.Push) {
		t.Helper()
		seen := map[int]bool{}
		for _, push := range pushes {
			if push.OpCode != 611951 && push.OpCode != 611952 {
				continue
			}
			seen[push.OpCode] = true
			data := push.Data.(map[string]any)
			if push.OpCode == 611951 {
				data = data["giftList"].([]any)[0].(map[string]any)
			}
			if data["selfState"] != int64(1) {
				t.Fatal("stale gift state", push)
			}
		}
		if !seen[611951] || !seen[611952] {
			t.Fatal("missing gift notifications", seen)
		}
	}
	actorPushes := reg.DrainPushes(session)
	peerPushes := m.Context.Drain(peer)
	check(actorPushes)
	check(peerPushes)
	if path := os.Getenv("SHIGUANG_UNION_SHARE_ADAPTER_FIXTURE"); path != "" {
		raw, er := json.MarshalIndent(map[string]any{"actor": actorPushes, "peer": peerPushes, "response": result.Response}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if len(m.Context.Drain(peer)) != 0 {
		t.Fatal("peer replayed consumed notifications")
	}
	if call("receive", map[string]any{"unionId": int64(71), "giftId": int64(1)}).Response.Code == nil {
		t.Fatal("duplicate accepted")
	}
	session.RoleID++
	if call("get", map[string]any{"unionId": int64(71), "giftId": int64(1)}).Response.Code == nil {
		t.Fatal("session owner mismatch accepted")
	}
}
