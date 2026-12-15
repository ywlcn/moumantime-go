package progression

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestSixCampHuntWebSockets(t *testing.T) {
	p := os.Getenv("SIX_HUNT_WS_SEED")
	if p == "" {
		t.Skip("real DB seed required; create via TestSixCampHuntActualMeritConcurrent with SIX_HUNT_WS_SEED")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	seed := map[string]any{}
	if err = json.Unmarshal(raw, &seed); err != nil {
		t.Fatal(err)
	}
	account, world := seed["account"].(string), seed["world"].(string)
	peer := account + "-unqualified-peer"
	now := time.Unix(gameconfig.Number(seed["now"]), 0)
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.OpenConfig(os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	actor, err := store.LoadOrCreate(account, func() *storage.Role { t.Fatal("missing earned-merit seed"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.LoadOrCreate(peer, func() *storage.Role { return user.Initial(peer) })
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]*storage.Role{account: actor, peer: other}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampHunt(reg, world)
	m.registerSixCampBase(reg, world)
	reg.PollChanges = ctx.PollChanges
	reg.DrainPushes = ctx.Drain
	reg.BroadcastResult = ctx.BroadcastResult
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		a, _ := obj["token"].(string)
		r := roles[a]
		if r == nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid seed ticket")}, nil
		}
		s.Account = a
		s.RoleID = r.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": r.ID}}}, nil
	})
	server := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer server.Close()
	write := func(c *websocket.Conn, v any) {
		t.Helper()
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err = c.WriteMessage(websocket.BinaryMessage, raw); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		d := msgpack.NewDecoder(bytes.NewReader(raw))
		d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
			n, err := d.DecodeMapLen()
			if err != nil {
				return nil, err
			}
			m := map[string]any{}
			for i := 0; i < n; i++ {
				k, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				v, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		})
		out := map[string]any{}
		if err = d.Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	wires := map[string]string{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			if op, _ := message.Integer(v["opCode"]); op == 2760124 {
				raw, er := msgpack.Marshal(v)
				if er != nil {
					t.Fatal(er)
				}
				wires["teamPush"] = base64.StdEncoding.EncodeToString(raw)
			}
			n, _ := message.Integer(v[""])
			if n == seq {
				return v
			}
		}
	}
	connect := func(account string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		write(c, map[string]any{"": int64(1), "mod": "user", "op": "login", "data": map[string]any{"token": account}})
		if v := response(c, 1); v["code"] != nil {
			t.Fatal(v)
		}
		return c
	}
	a, b := connect(account), connect(peer)
	defer a.Close()
	defer b.Close()
	seq := int64(2)
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "sixCamp", "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatalf("%s %+v", op, v)
		}
		if want {
			raw, err := msgpack.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(raw)
		}
		return v
	}

	args := map[string]any{"activityId": 812, "count": 42}
	call(b, "huntScore", args, false)
	for _, n := range []any{0, -1, 43, 1.5, "1"} {
		call(a, "huntScore", map[string]any{"activityId": 812, "count": n}, false)
	}
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		windows = append(windows, c)
		defer c.Close()
		write(c, map[string]any{"": 1000 + i, "mod": "sixCamp", "op": "huntScore", "data": args})
	}
	wins := 0
	for i, c := range windows {
		v := response(c, int64(1000+i))
		if v["code"] == nil {
			wins++
			if gameconfig.Number(v["data"].(map[string]any)["gainScore"]) != 420 {
				t.Fatal(v)
			}
			raw, er := msgpack.Marshal(v)
			if er != nil {
				t.Fatal(er)
			}
			wires["huntScore"] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate hunt", wins)
	}
	c := connect(account)
	defer c.Close()
	call(c, "huntScore", map[string]any{"activityId": 812, "count": 1}, false)
	final, err := store.LoadOrCreate(account, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(final, 36147) != 0 || gameplay.Get(final, gameplay.Key(13005, 139002)) != 4620 || gameplay.Get(final, gameplay.Key(16063, 8121260)) != 4620 {
		t.Fatal("post-reconnect hunting mismatch")
	}
	var ledger struct{ Period, Score int64 }
	if er := json.Unmarshal(final.Data["six-camp:score"], &ledger); er != nil || ledger.Score != 4200 {
		t.Fatal("hunt changed ranking", ledger, er)
	}
	if out := os.Getenv("SIX_HUNT_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
