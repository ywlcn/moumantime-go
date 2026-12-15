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

func TestFiveHillBudoNativeCompactWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	init := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1000)
		r.Set(gameplay.Key(2004, 5037), 1)
		r.Set(gameplay.Key(2004, 5070), 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(gameplay.Key(13005, 137014), 1)
		if er := e.Sync(r); er != nil {
			t.Fatal(er)
		}
		return r
	}
	r, err := st.LoadOrCreate("native-fivehill-wire", func() *storage.Role { return init("native-fivehill-wire") })
	if err != nil {
		t.Fatal(err)
	}
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: init}}).RegisterHandlers(reg)
	frames := map[string]string{}
	for i, tc := range []struct {
		module, op string
		data       any
	}{
		{"fiveHill", "enterMap", map[string]any{"activityId": uint16(863), "mapId": uint8(1)}},
		{"fiveHill", "roll", map[string]any{"activityId": uint16(863), "mapId": uint8(1), "points": uint8(1)}},
		{"fiveHill", "enterMap", map[string]any{"activityId": uint16(863), "mapId": uint8(1)}},
		{"fiveHill", "executeEvent", map[string]any{"activityId": uint16(863)}},
		{"budo", "enter", map[string]any{"activityId": uint16(864)}},
		{"fiveHill", "exit", nil},
	} {
		raw, err := msgpack.Marshal(map[string]any{"": int64(i + 10), "mod": tc.module, "op": tc.op, "data": tc.data})
		if err != nil {
			t.Fatal(err)
		}
		var q proto.Request
		if err = msgpack.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatalf("%s compact wire: %+v %v", tc.op, out.Response, err)
		}
		wire, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		key := tc.op
		if key == "enterMap" && i > 0 {
			key = "enterMapPending"
		}
		frames[key] = base64.StdEncoding.EncodeToString(wire)
		if tc.op == "roll" {
			saved, er := st.LoadOrCreate(s.Account, nil)
			if er != nil {
				t.Fatal(er)
			}
			var journey gameplay.FiveHillJourney
			if er = json.Unmarshal(saved.Data["five-hill:journey:863"], &journey); er != nil {
				t.Fatal(er)
			}
			if journey.Pos != 1001 || journey.Pending == 0 || gameplay.Get(saved, gameplay.Key(11154, 1)) != 1000 {
				t.Fatal("roll destination must persist independently of native animation start")
			}
		}
	}
	if file := os.Getenv("SHIGUANG_FIVEHILL_NATIVE_WIRE"); file != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
