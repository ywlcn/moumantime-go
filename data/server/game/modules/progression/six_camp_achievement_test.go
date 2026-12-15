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

func TestSixCampAchievementWebSockets(t *testing.T) {
	p := os.Getenv("SIX_ACHIEVEMENT_SEED")
	if p == "" {
		t.Skip("real DB seed required; create via TestSixCampHuntActualMeritConcurrent with SIX_ACHIEVEMENT_SEED")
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
	m.registerActivities(reg)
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
		write(c, map[string]any{"": seq, "mod": "activity", "op": op, "data": data})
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

	args := map[string]any{"activityId": 812, "idList": []int64{12614}}
	call(b, "getConditionRewards", args, false)
	for _, ids := range []any{[]int64{}, []int64{99999}, []int64{12611}, []int64{12614, 12624}} {
		call(a, "getConditionRewards", map[string]any{"activityId": 812, "idList": ids}, false)
	}
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		defer c.Close()
		windows = append(windows, c)
		write(c, map[string]any{"": 1000 + i, "mod": "activity", "op": "getConditionRewards", "data": args})
	}
	wins := 0
	for i, c := range windows {
		v := response(c, int64(1000+i))
		if v["code"] == nil {
			wins++
			raw, er := msgpack.Marshal(v)
			if er != nil {
				t.Fatal(er)
			}
			wires["claim"] = base64.StdEncoding.EncodeToString(raw)
			for {
				push := read(c)
				if op, _ := message.Integer(push["opCode"]); op == 1007 {
					raw, er := msgpack.Marshal(push)
					if er != nil {
						t.Fatal(er)
					}
					wires["conditions"] = base64.StdEncoding.EncodeToString(raw)
					break
				}
			}
		}
	}
	if wins != 1 {
		t.Fatal("duplicate achievement WS", wins)
	}
	c := connect(account)
	defer c.Close()
	call(c, "getConditionRewards", map[string]any{"activityId": 812, "idList": []int64{12624}}, false)
	detail := call(c, "detail", map[string]any{"activityId": 812}, true)
	_ = detail
	final, err := store.LoadOrCreate(account, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(final, gameplay.Key(13005, 101000)) != gameconfig.Number(seed["jade"])+10 || gameplay.Get(final, gameplay.Key(13005, 139002)) != 4620 || gameplay.Get(final, gameplay.Key(16063, 8121260)) != 4620 {
		t.Fatal("achievement failed balance conservation")
	}
	if out := os.Getenv("SIX_ACHIEVEMENT_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
