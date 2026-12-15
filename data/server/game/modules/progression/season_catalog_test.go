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

func TestSeasonCatalogNativeClaimPurchaseAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }}
	account := "season-native-catalog"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(5001, 30)
		r.Set(gameplay.Key(2004, 8021), 1)
		return e.Grant(r, gameplay.NewAward(), 101000, 1000)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerActivities(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, data map[string]any, want bool) {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %v code %v", op, er, out.Response.Code)
		}
	}
	call("getConditionRewards", map[string]any{"activityId": int64(858), "idList": []any{int64(20105)}}, false)
	call("getConditionRewards", map[string]any{"activityId": int64(858), "idList": []any{int64(20100), int64(20101)}}, true)
	call("getConditionRewards", map[string]any{"activityId": int64(858), "idList": []any{int64(21000)}}, true)
	call("buyMall", map[string]any{"activityId": int64(858), "mallId": int64(1), "count": int64(1)}, true)
	call("getFundsAward", map[string]any{"activityId": int64(858)}, true)
	call("getConditionRewards", map[string]any{"activityId": int64(858), "idList": []any{int64(24004)}}, false)
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m.Context.Store = store
	call("getConditionRewards", map[string]any{"activityId": int64(858), "idList": []any{int64(20100)}}, false)
	call("buyMall", map[string]any{"activityId": int64(858), "mallId": int64(1), "count": int64(1)}, false)
	call("getFundsAward", map[string]any{"activityId": int64(858)}, false)
}
