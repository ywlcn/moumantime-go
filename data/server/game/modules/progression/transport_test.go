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
	"strconv"
	"testing"
	"time"
)

func TestTransportRegisteredConsumer(t *testing.T) {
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
	const account = "transport-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8012), true)
		r.Set(gameplay.Key(13005, 171301), 100)
		for i := 0; i < 10; i++ {
			if _, er := e.Transport(r, "draw", 1, 1, false, nil); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerTransport(reg)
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
		{"enter", "enter", map[string]any{"activityId": int64(847)}, true},
		{"draw", "draw", map[string]any{"activityId": int64(847), "regionId": int64(1), "count": int64(10), "isHigh": false}, true},
		{"log", "drawLog", map[string]any{"activityId": int64(847)}, true},
		{"invalid", "draw", map[string]any{"activityId": int64(847), "regionId": int64(1), "count": int64(1), "isHigh": int64(1)}, false},
	} {
		out, err := reg.Dispatch(s, proto.Request{Sequence: int64(i + 1), Module: "transport", Operation: tc.op, Data: tc.data})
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
	for _, row := range cfg.Tables["TransportSpecialty"] {
		id := row.N("tid")
		if gameplay.Get(r, gameplay.Key(13005, id)) > 0 {
			out, er := reg.Dispatch(s, proto.Request{Sequence: 5, Module: "transport", Operation: "giveGift", Data: map[string]any{"activityId": int64(847), "giftMap": map[string]any{strconv.FormatInt(id, 10): int64(1)}}})
			if er != nil || out.Response.Code != nil {
				t.Fatalf("gift %+v %v", out, er)
			}
			raw, er := msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			frames["gift"] = base64.StdEncoding.EncodeToString(raw)
			break
		}
	}
	frames["detail"], err = e.GenericActivityDetail(r, 847)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_TRANSPORT_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
