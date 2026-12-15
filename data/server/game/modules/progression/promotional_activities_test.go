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

func TestPromotionalNativePaymentAndClaimRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }}
	account := "promotional-native"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1060), 1)
		r.Set(gameplay.Key(2004, 1002), 1)
		return e.Grant(r, gameplay.NewAward(), 101035, 100)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerActivities(reg)
	m.registerRecharge(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	claim := proto.Request{Sequence: 1, Module: "activity", Operation: "getConditionRewards", Data: map[string]any{"activityId": int64(870), "idList": []any{int64(1)}}}
	if out, err := reg.Dispatch(s, claim); err != nil || out.Response.Code == nil {
		t.Fatal("unpaid reward accepted", err)
	}
	pay := proto.Request{Sequence: 2, Module: "recharge", Operation: "tongBaoRecharge", Data: map[string]any{"activityId": int64(869), "mallId": int64(101)}}
	for i := 0; i < 2; i++ {
		if out, err := reg.Dispatch(s, pay); err != nil || out.Response.Code != nil {
			t.Fatal("payment/replay", out.Response.Code, err)
		}
	}
	claim.Sequence = 3
	if out, err := reg.Dispatch(s, claim); err != nil || out.Response.Code != nil {
		t.Fatal("earned reward refused", out.Response.Code, err)
	}
	claim.Sequence = 4
	if out, err := reg.Dispatch(s, claim); err != nil || out.Response.Code == nil {
		t.Fatal("duplicate award accepted", err)
	}
	rows, err := store.RolesByAccount([]string{account})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(rows[account], gameplay.Key(13005, 101035)) != 99 || gameplay.Get(rows[account], 1015) != 1 {
		t.Fatal("payment counted twice")
	}
}
