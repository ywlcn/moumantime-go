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

func TestEvergrandeRoutesReceiptAndBinding(t *testing.T) {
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
	(&Module{Context: ctx}).registerEvergrandeWorld(reg, "eg-world", "eg-unions")
	r, err := st.Transaction("eg-actor", func() *storage.Role { return user.Initial("eg-actor") }, func(r *storage.Role) error {
		r.ID = 87651
		r.Set(gameplay.Key(2004, 6000), 1)
		r.Set(gameplay.Key(13005, 156104), 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(seq int64, op string, args any) message.Result {
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "evergrande", Operation: op, Data: args})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if call(1, "getUnionHomeInfo", nil).Response.Code == nil {
		t.Fatal("unbound activity opened")
	}
	rules := gameplay.EvergrandeHostingRules{ActivityID: 865, Begin: e.Sec() - 100, End: e.Sec() + 3600, Limit: 1}
	put := func(account, key string, v any) {
		_, err := st.Transaction(account, func() *storage.Role { return &storage.Role{Account: account, ID: 90001, Attributes: map[string]any{}} }, func(r *storage.Role) error {
			if r.Data == nil {
				r.Data = map[string]json.RawMessage{}
			}
			b, er := json.Marshal(v)
			r.Data[key] = b
			return er
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	put("eg-world", "evergrande:rules:865", rules)
	snapshot := gameplay.EvergrandeUnionSnapshot{Begin: rules.Begin, LockedAt: rules.Begin + 1, Registry: gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{77: {ID: 77, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: r.Account, Job: 1}}}}}}
	put("eg-unions", "evergrande:union-snapshot:865", snapshot)
	args := map[string]any{"activityId": 865, "tributeItem": 156104, "count": 1}
	if call(2, "tribute", args).Response.Code != nil || call(2, "tribute", args).Response.Code != nil {
		t.Fatal("receipt rejected")
	}
	loaded, err := st.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	if err != nil || gameplay.Get(loaded, gameplay.Key(13005, 156104)) != 1 {
		t.Fatal("receipt double deducted", err)
	}
	args["count"] = 2
	if call(2, "tribute", args).Response.Code == nil {
		t.Fatal("changed request replay accepted")
	}
	home := call(3, "getUnionHomeInfo", nil)
	if home.Response.Code != nil || home.Response.Data.(map[string]any)["exp"] != int64(40) {
		t.Fatal("native noarg home", home)
	}
	if call(4, "getTributeRecord", nil).Response.Code != nil {
		t.Fatal("native record")
	}
	if call(5, "hostingInfos", map[string]any{"activityId": 865, "unionId": 77}).Response.Code != nil {
		t.Fatal("hosting route")
	}
	if call(6, "getUnionHomeInfo", map[string]any{"activityId": 865}).Response.Code == nil {
		t.Fatal("unexpected noarg field accepted")
	}
	if call(7, "getUnionBidInfo", nil).Response.Code == nil {
		t.Fatal("unbound bid query accepted")
	}
	put("eg-world", "evergrande:bid-query-rules:865", gameplay.EvergrandeBidQueryRules{Begin: rules.Begin, End: rules.End, DailyCount: 3, FundAdd: 2, FundKeys: []int64{123}})
	put(r.Account, "evergrande:bid-progress:865", gameplay.EvergrandeBidMemberProgress{Begin: rules.Begin, Round: 2})
	put(r.Account, "evergrande:holdings:865", gameplay.EvergrandeHoldings{Begin: rules.Begin, Estates: []gameplay.EvergrandeHolding{}})
	_, err = st.Transaction(r.Account, func() *storage.Role { return user.Initial(r.Account) }, func(r *storage.Role) error {
		r.Set(1181, 865)
		r.Set(gameplay.Key(13005, 156103), 16)
		r.Set(4181, 2)
		r.Set(5181, e.Sec())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	query := call(8, "getUnionBidInfo", nil)
	if query.Response.Code != nil {
		t.Fatal("native noarg bid query", query)
	}
	list := query.Response.Data.(map[string]any)["memberBidInfoList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["price"] != int64(200) {
		t.Fatal("bid price response", list)
	}
	if call(9, "getUnionBidInfo", map[string]any{"unionId": 77}).Response.Code == nil {
		t.Fatal("client chose bid roster")
	}
	for _, step := range []struct {
		seq, kind, old, want int64
	}{{10, 1, 0, 1}, {11, 2, 1, 2}, {12, 3, 2, 0}} {
		request := map[string]any{"activityId": 865, "unionId": 77, "memberId": r.ID, "type": step.kind, "oldState": step.old}
		for replay := 0; replay < 2; replay++ {
			if result := call(step.seq, "modifyHosting", request); result.Response.Code != nil {
				t.Fatalf("self hosting/replay %d: %v", step.kind, result.Response.Code)
			}
			loaded, err := st.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
			if err != nil || gameplay.Get(loaded, 14181) != step.want {
				t.Fatalf("receipt overwrote own hosting state: kind=%d got=%d err=%v", step.kind, gameplay.Get(loaded, 14181), err)
			}
			if gameplay.Get(loaded, gameplay.Key(13005, 156103)) != 16 {
				t.Fatal("hosting changed assets")
			}
		}
		st.Close()
		st, err = storage.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		ctx.Store = st
		loaded, err := st.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
		if err != nil || gameplay.Get(loaded, 14181) != step.want {
			t.Fatalf("reopened own hosting state: want=%d err=%v", step.want, err)
		}
	}
	if call(20, "useAddBidCountItem", map[string]any{"count": 1}).Response.Code == nil {
		t.Fatal("unbound bid item accepted")
	}
	put("eg-world", "evergrande:bid-item-rules:865", gameplay.EvergrandeBidItemRules{Begin: rules.Begin, End: rules.End, Item: 156107})
	_, err = st.Transaction(r.Account, func() *storage.Role { return user.Initial(r.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 156107), 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		out := call(21, "useAddBidCountItem", map[string]any{"count": 2})
		if out.Response.Code != nil {
			t.Fatal("bid item/replay refused", out.Response.Code)
		}
	}
	if call(21, "useAddBidCountItem", map[string]any{"count": 1}).Response.Code == nil {
		t.Fatal("changed replay accepted")
	}
	if call(22, "useAddBidCountItem", map[string]any{"count": 1, "itemId": 156107}).Response.Code == nil {
		t.Fatal("client selected item")
	}
	if call(23, "useAddBidCountItem", map[string]any{"count": 1}).Response.Code == nil {
		t.Fatal("empty inventory accepted")
	}
	if call(24, "getUnionBidInfo", nil).Response.Code != nil {
		t.Fatal("refusal prevented followup")
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = st
	loaded, err = st.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	if err != nil || gameplay.Get(loaded, 4181) != 4 || gameplay.Get(loaded, gameplay.Key(13005, 156107)) != 0 {
		t.Fatal("bid item replay/reopen mismatch", err)
	}
}
