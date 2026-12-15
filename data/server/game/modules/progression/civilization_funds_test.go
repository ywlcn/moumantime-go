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

func TestCivilizationFundRegistryRejectsPredecessorBypass(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC) }}
	account := "fund-route"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1003), 1)
		r.Set(gameplay.Key(2004, 1023), 1)
		r.Set(5001, 1000)
		return e.Grant(r, gameplay.NewAward(), 101000, 1000)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}
	m.registerActivities(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	claim := func(id int64) message.Result {
		out, err := reg.Dispatch(s, proto.Request{Sequence: id, Module: "activity", Operation: "getConditionRewards", Data: map[string]any{"activityId": id, "idList": []any{int64(1)}}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := claim(619); out.Response.Code == nil {
		t.Fatal("raw registry bypassed predecessor")
	}
	if out := claim(801); out.Response.Code != nil {
		t.Fatal("base normal claim refused", out.Response.Code)
	}
	if _, err := store.Transaction(account, nil, func(r *storage.Role) error {
		if _, err := e.GenericActivityCommand(r, 801, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
			return err
		}
		_, err := e.GenericActivityCommand(r, 801, "getFundsAward", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if out := claim(619); out.Response.Code != nil {
		t.Fatal("completed predecessor still blocks", out.Response.Code)
	}
	if out := claim(619); out.Response.Code == nil {
		t.Fatal("duplicate registry claim accepted")
	}
}
