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

func TestMusterArmyRegisteredConsumer(t *testing.T) {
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
	const account = "muster-consumer"
	maker := func() *storage.Role { return user.Initial(account) }
	r, err := st.Transaction(account, maker, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5022), true)
		r.Set(gameplay.Key(13005, 135003), 10)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerMusterArmy(reg)
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	frames := map[string]any{}
	seq := int64(0)
	call := func(name, op string, args map[string]any, ok bool) map[string]any {
		seq++
		args["activityId"] = int64(843)
		out, err := reg.Dispatch(session, proto.Request{Sequence: seq, Module: "musterArmy", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %+v %v", name, out, err)
		}
		raw, err := msgpack.Marshal(out.Response)
		if err != nil {
			t.Fatal(err)
		}
		frames[name] = base64.StdEncoding.EncodeToString(raw)
		if ok {
			n := len(out.Pushes)
			if n == 0 || out.Pushes[n-1].OpCode != 2060001 || out.Pushes[n-1].Sequence != -3 {
				t.Fatal("missing original state push")
			}
			push, err := msgpack.Marshal(out.Pushes[n-1])
			if err != nil {
				t.Fatal(err)
			}
			frames[name+"Push"] = base64.StdEncoding.EncodeToString(push)
		}
		encoded, err := json.Marshal(out.Response.Data)
		if err != nil {
			t.Fatal(err)
		}
		var data map[string]any
		_ = json.Unmarshal(encoded, &data)
		return data
	}
	call("enter", "enter", map[string]any{}, true)
	call("locked", "toggle", map[string]any{"type": int64(2)}, false)
	tip := call("tips", "tips", map[string]any{}, true)["tips"].(map[string]any)
	from, to := tip["from"].(map[string]any), tip["to"].(map[string]any)
	call("kill", "kill", map[string]any{"boom": false, "fromx": from["x"], "fromy": from["y"], "tox": to["x"], "toy": to["y"]}, true)
	call("claim", "claim", map[string]any{}, true)
	call("claimed", "claim", map[string]any{}, false)
	call("option", "drawoptional", map[string]any{"params": []any{map[string]any{"id": int64(1), "index": int64(1)}}}, true)
	call("draw", "draw", map[string]any{"count": int64(10)}, true)
	call("invalid", "kill", map[string]any{"boom": false, "fromx": int64(0), "fromy": int64(0), "tox": int64(9), "toy": int64(0)}, false)
	r, err = st.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	frames["detail"], err = e.GenericActivityDetail(r, 843)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("FAST_MUSTER_WIRE"); p != "" {
		raw, err := json.Marshal(frames)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
