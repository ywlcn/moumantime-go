package progression

import (
	"encoding/base64"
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

func TestFairyRabbitRegisteredConsumer(t *testing.T) {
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
	const account = "fairy-rabbit-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8035), true)
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerFairyRabbit(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	initial, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	frames["initial"] = initial

	seq := int64(0)
	call := func(name, op string, data map[string]any, ok bool) {
		seq++
		data["activityId"] = int64(846)
		out, err := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "fairyRabbit", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v %v", name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[name] = base64.StdEncoding.EncodeToString(raw)
	}
	call("enter", "enter", map[string]any{}, true)
	call("unselected", "draw", map[string]any{}, false)
	for floor := int64(1); floor <= 3; floor++ {
		call("select"+fmt.Sprint(floor), "selectBigReward", map[string]any{"floor": floor, "index": int64(0), "id": int64(1)}, true)
	}
	call("locked", "drawAll", map[string]any{}, false)
	for i := 0; i < 10; i++ {
		call("draw"+fmt.Sprint(i), "draw", map[string]any{}, true)
	}
	call("all", "drawAll", map[string]any{}, true)
	call("invalid", "selectBigReward", map[string]any{"floor": int64(3), "index": int64(1), "id": int64(0)}, false)

	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 846)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_FAIRY_RABBIT_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
