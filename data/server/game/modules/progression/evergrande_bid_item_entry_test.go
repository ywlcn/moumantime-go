package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestEvergrandeBidItemFullRegistry(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792400000, 0) }}
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	const actor = "bid-item-full-entry"
	const world = "\x00system/evergrande/1"
	put := func(account string, init func() *storage.Role, mutate func(*storage.Role)) {
		_, er := st.Transaction(account, init, func(r *storage.Role) error { mutate(r); return nil })
		if er != nil {
			t.Fatal(er)
		}
	}
	private := func(r *storage.Role, key string, value any) {
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		b, er := json.Marshal(value)
		if er != nil {
			t.Fatal(er)
		}
		r.Data[key] = b
	}
	put(actor, func() *storage.Role { return user.Initial(actor) }, func(r *storage.Role) {
		r.ID = 87651
		r.Set(1061, 1)
		r.Set(1181, 865)
		r.Set(gameplay.Key(2004, 6000), 1)
		r.Set(gameplay.Key(13005, 156107), 2)
		r.Set(4181, 1)
		r.Set(5181, e.Sec())
	})
	s := &message.Session{Account: actor, RoleID: 87651, Authenticated: true}
	call := func(seq int64, fields any) message.Result {
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "evergrande", Operation: "useAddBidCountItem", Data: fields})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	if call(1, map[string]any{"count": 1}).Response.Code == nil {
		t.Fatal("missing bindings accepted")
	}
	rules := gameplay.EvergrandeHostingRules{ActivityID: 865, Begin: e.Sec() - 100, End: e.Sec() + 3600, Limit: 1}
	put(world, func() *storage.Role {
		return &storage.Role{ID: 9000000000865, Account: world, Attributes: map[string]any{}}
	}, func(r *storage.Role) {
		private(r, "evergrande:rules:865", rules)
		private(r, "evergrande:bid-query-rules:865", gameplay.EvergrandeBidQueryRules{Begin: rules.Begin, End: rules.End, DailyCount: 3, FundAdd: 2, FundKeys: []int64{123}})
		private(r, "evergrande:bid-item-rules:865", gameplay.EvergrandeBidItemRules{Begin: rules.Begin, End: rules.End, Item: 156107})
	})
	put(unionAccount, unionInitial, func(r *storage.Role) {
		private(r, "evergrande:union-snapshot:865", gameplay.EvergrandeUnionSnapshot{Begin: rules.Begin, LockedAt: rules.Begin + 1, Registry: gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{77: {ID: 77, Members: map[int64]gameplay.UnionMember{87651: {ID: 87651, Account: actor, Job: 1}}}}}})
	})
	put(actor, func() *storage.Role { return user.Initial(actor) }, func(r *storage.Role) {
		private(r, "evergrande:bid-progress:865", gameplay.EvergrandeBidMemberProgress{Begin: rules.Begin, Round: 1})
	})
	for i := 0; i < 2; i++ {
		if out := call(2, map[string]any{"count": 1}); out.Response.Code != nil || out.Response.Changed == nil {
			t.Fatal("registered request/replay failed", out.Response.Code)
		}
	}
	if call(2, map[string]any{"count": 2}).Response.Code == nil {
		t.Fatal("replay parameters changed")
	}
	if call(3, map[string]any{"count": 1, "activityId": 865}).Response.Code == nil {
		t.Fatal("extra activity accepted")
	}
	if call(4, map[string]any{"count": 2}).Response.Code == nil {
		t.Fatal("insufficient inventory accepted")
	}
	if call(5, map[string]any{"count": 1}).Response.Code != nil {
		t.Fatal("valid request after refusals failed")
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	r, err := st.LoadOrCreate(actor, func() *storage.Role { return user.Initial(actor) })
	if err != nil || gameplay.Get(r, 4181) != 3 || gameplay.Get(r, gameplay.Key(13005, 156107)) != 0 {
		t.Fatal("default-world persisted debit/count mismatch", err)
	}
}
