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

func TestPrivilegeCardNativePurchaseRouteReopenAndClaim(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := "privilege-native-purchase"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1006), 1)
		return e.Grant(r, gameplay.NewAward(), 101035, 500)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerRecharge(reg)
	m.registerPrivilegeCards(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "recharge", Operation: "tongBaoRecharge", Data: map[string]any{"activityId": 0, "mallId": 120000000}}
	for attempt := 0; attempt < 2; attempt++ {
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatal("native purchase", out.Response.Code, err)
		}
		popup := false
		active := attempt == 1 // Replay need not resend unchanged entitlement fields.
		for i := 0; i < len(out.Response.Changed); i += 2 {
			key, _ := message.Integer(out.Response.Changed[i])
			if key == 4015 {
				popup = true
			}
			if key == 28063 {
				active = out.Response.Changed[i+1] == true
			}
		}
		if !popup || !active {
			t.Fatal("client purchase popup/active flag missing")
		}
	}
	second, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	saved, err := second.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(13005, 101035)) != 470 || gameplay.Get(saved, 1025) != now.Unix()+30*86400 || gameplay.Get(saved, 28063) != 1 || gameplay.Get(saved, 4015) != 0 {
		t.Fatal("purchase not durable or popup persisted")
	}
	q = proto.Request{Sequence: 2, Module: "privilegeCard", Operation: "getAward", Data: map[string]any{"type": 1}}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("daily claim", out.Response.Code, err)
	}
	out, err = reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("daily duplicate should refuse without disconnect", err)
	}
}

func TestMarketPotPurchaseActivates(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 11, 5, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := "market-pot-purchase"
	if _, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		return e.Grant(r, gameplay.NewAward(), 101035, 20)
	}); err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerRecharge(reg)
	s := &message.Session{Account: account, Authenticated: true}
	buy := func(seq int64) message.Result {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "recharge", Operation: "tongBaoRecharge", Data: map[string]any{"activityId": 0, "mallId": 120000004}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := buy(1)
	if out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	saved, err := store.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 13074) != -1 || gameplay.Get(saved, gameplay.Key(13005, 101035)) != 8 || gameplay.Get(saved, gameplay.Key(2004, 990)) != 1 {
		t.Fatalf("pot %d tongbao %d market %d", gameplay.Get(saved, 13074), gameplay.Get(saved, gameplay.Key(13005, 101035)), gameplay.Get(saved, gameplay.Key(2004, 990)))
	}
	if out = buy(2); out.Response.Code == nil {
		t.Fatal("second pot purchase should refuse")
	}
}
