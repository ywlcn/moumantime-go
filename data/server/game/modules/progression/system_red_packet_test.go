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
)

func TestSystemRedPacketRoutes(t *testing.T) {
	cfg, er := gameconfig.Load("../../../pkg/gameconfig/data")
	if er != nil {
		t.Fatal(er)
	}
	st, er := storage.New(t.TempDir())
	if er != nil {
		t.Fatal(er)
	}
	defer st.Close()
	e := &gameplay.Engine{Config: cfg}
	acc := "packet-route"
	r := user.Initial(acc)
	r.Set(1061, 991)
	r.Set(gameplay.Key(13005, 122508), 10000)
	st.LoadOrCreate(acc, func() *storage.Role { return r })
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}
	m.registerConsumables(reg)
	m.registerSystemRedPacket(reg, "packet-route-world")
	s := &message.Session{Account: acc, RoleID: r.ID, Authenticated: true}
	seq := int64(0)
	wires := map[string]string{}
	call := func(mod, op string, data any, good bool) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: mod, Operation: op, Data: data})
		if er != nil || (out.Response.Code == nil) != good {
			t.Fatalf("%s %v %v", op, out.Response, er)
		}
		if good {
			encoded, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(encoded)
		}
		return out
	}
	id := ""
	for i := 0; i < 10000; i++ {
		out := call("item", "useItem", map[string]any{"tid": 122508, "count": 1, "arg1": []any{}, "arg2": []any{}}, true)
		for _, p := range out.Pushes {
			if p.OpCode == 12350 {
				encoded, err := msgpack.Marshal(p.Data)
				if err != nil {
					t.Fatal(err)
				}
				var native struct {
					Pending []map[string]any `msgpack:"pendingList"`
				}
				if err = msgpack.Unmarshal(encoded, &native); err != nil {
					t.Fatal(err)
				}
				if len(native.Pending) == 0 || native.Pending[0]["packetId"] == nil || native.Pending[0]["configId"] == nil || native.Pending[0]["shareExpiredTime"] == nil {
					t.Fatal("native pending fields missing", native)
				}
				wires["pending"] = base64.StdEncoding.EncodeToString(encoded)
				rows := p.Data.(map[string]any)["pendingList"].([]gameplay.SystemPacketPending)
				if len(rows) > 0 {
					id = rows[0].PacketID
				}
			}
		}
		if id != "" {
			break
		}
	}
	if id == "" {
		t.Fatal("real producer push missing")
	}
	call("systemRedPacket", "open", map[string]any{"packetId": id}, false)
	call("systemRedPacket", "send", map[string]any{"packetId": id, "channel": 7}, false)
	call("systemRedPacket", "send", map[string]any{"packetId": id, "channel": 1}, true)
	call("systemRedPacket", "open", map[string]any{"packetId": id}, true)
	req := map[string]any{"packetId": id}
	call("systemRedPacket", "draw", req, true)
	out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "systemRedPacket", Operation: "draw", Data: req})
	if er != nil || out.Response.Code != nil {
		t.Fatal("retry")
	}
	call("systemRedPacket", "open", req, true)
	call("systemRedPacket", "draw", req, false)
	call("systemRedPacket", "abandon", req, false)
	call("systemRedPacket", "open", map[string]any{"packetId": []any{id}}, false)
	if p := os.Getenv("SYSTEM_PACKET_WIRE"); p != "" {
		raw, err := json.Marshal(wires)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
