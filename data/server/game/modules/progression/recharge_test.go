package progression

import (
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestTongBaoRechargeRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)) }}
	r, err := store.Transaction("tong-bao-route", func() *storage.Role { return user.Initial("tong-bao-route") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8019), 1)
		return e.Grant(r, gameplay.NewAward(), 101035, 100)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).registerRecharge(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "recharge", Operation: "tongBaoRecharge", Data: map[string]any{"activityId": 0, "mallId": 100000000}}
	for i := 0; i < 2; i++ {
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatal(out, err)
		}
		b, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		var wire map[string]any
		if err = msgpack.Unmarshal(b, &wire); err != nil {
			t.Fatal(err)
		}
		changed := wire["changed"].([]any)
		found := false
		for j := 0; j < len(changed); j += 2 {
			key, _ := message.Integer(changed[j])
			if key == 4015 {
				a := changed[j+1].(map[string]any)
				found = len(a["ids"].([]any)) == 1 && len(a["counts"].([]any)) == 1
			}
		}
		if !found {
			t.Fatal("native award missing", wire)
		}
	}
	r, err = store.LoadOrCreate(s.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 101035)) != 94 || gameplay.Get(r, 1015) != 6 || gameplay.Get(r, 4015) != 0 {
		t.Fatal("duplicate or persisted popup", r.Attributes)
	}
	q.Sequence = 2
	if gameplay.Get(r, 2323) != 120 || gameplay.Get(r, gameplay.Key(1323, 5)) != 6 {
		t.Fatal("recharge activity not counted exactly once", r.Attributes)
	}
	q.Data = map[string]any{"activityId": 0, "mallId": 100000006}
	out, err := reg.Dispatch(s, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("insufficient balance must refuse without disconnect", out, err)
	}
}
