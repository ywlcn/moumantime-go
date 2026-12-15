package progression

import (
	"encoding/base64"
	"encoding/json"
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

func TestLotteryWheelRegisteredConsumer(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const account = "lottery-wheel-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8023), true)
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerLotteryWheel(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	initial, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	frames["initial"] = initial
	for i, tc := range []struct {
		name, op string
		data     map[string]any
		ok       bool
	}{
		{"wish", "setWish", map[string]any{"activityId": int64(849), "wishIndex": int64(2)}, true},
		{"draw", "draw", map[string]any{"activityId": int64(849), "times": int64(10), "drawItemType": int64(0)}, true},
		{"invalid", "draw", map[string]any{"activityId": int64(849), "times": "10", "drawItemType": int64(0)}, false},
	} {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "lotteryWheel", Operation: tc.op, Data: tc.data})
		if err != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatalf("%s %+v %v", tc.name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[tc.name] = base64.StdEncoding.EncodeToString(raw)
	}

	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 849)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_LOTTERY_WHEEL_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
