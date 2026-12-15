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
	rolemod "shiguang/game/modules/role"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSkyBattleChatWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	prefix := fmt.Sprintf("sky-team-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	testServer := time.Now().UnixNano() % 1000000000000
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 8029), true)
			r.Set(1061, testServer)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
			if er := e.Sync(r); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerSkyBattleTeam(reg, world)
	m.registerChat(reg, world)
	m.registerActivities(reg)
	(&rolemod.Module{Context: ctx}).RegisterHandlers(reg)

	reg.PollChanges = ctx.PollChanges
	reg.DrainPushes = ctx.Drain
	reg.BroadcastResult = ctx.BroadcastResult
	// Dedicated test ticket route binds only the two pre-created isolated accounts.
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		account, _ := obj["token"].(string)
		r := roles[account]
		if r == nil || account == world {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid test ticket")}, nil
		}
		s.Account = account
		s.RoleID = r.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": r.ID}}}, nil
	})
	var handlers sync.WaitGroup
	gatewayHandler := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gatewayHandler.ServeHTTP(w, r)
	}))
	defer server.Close()
	// All client closes below execute before this wait; server.Close ignores
	// Hijacked WebSockets, which may still drain state after their last response.
	defer handlers.Wait()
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
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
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
	wires := map[string]string{}
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "skyBattle", "op": op, "data": data})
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

	other := func(c *websocket.Conn, mod, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatal(mod, op, v)
		}
		if want {
			raw, _ := msgpack.Marshal(v)
			wires[mod+"."+op] = base64.StdEncoding.EncodeToString(raw)
		}
		return v
	}
	other(a, "activity", "detail", map[string]any{"activityId": 805}, true)
	other(a, "chat", "pull", map[string]any{"roomId": "3-805"}, true)
	other(a, "role", "updateDt", []any{gameplay.Key(4329, 805), true, int64(10329), true}, true)
	other(a, "role", "updateDt", []any{int64(2329), true}, false)
	obj := map[string]any{"activityId": 805}
	created := call(a, "createTeam", map[string]any{"activityId": 805, "teamName": "真实联机"}, true)
	teamID := gameconfig.Number(created["data"].(map[string]any)["team"].(map[string]any)["teamId"])
	target := map[string]any{"activityId": 805, "teamId": teamID}
	teamWire := fmt.Sprintf("1004-805,%d", teamID)
	other(b, "chat", "pull", map[string]any{"roomId": teamWire}, false)
	call(b, "getTeamList", map[string]any{"activityId": 805, "zoneId": 1}, true)
	call(b, "searchTeam", target, true)
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(peer)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "skyBattle", "op": "applyJoin", "data": target})
	}
	successes := 0
	for i, c := range windows {
		if response(c, int64(1000+i))["code"] == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatal("duplicate application count", successes)
	}
	call(b, "agreeJoin", map[string]any{"activityId": 805, "applyPlayerId": roles[peer].ID, "agree": true}, false)
	call(a, "agreeJoin", map[string]any{"activityId": 805, "applyPlayerId": roles[peer].ID, "agree": true}, true)
	capture := func(c *websocket.Conn, key string, wantTeam int64) {
		t.Helper()
		write(c, "p")
		for {
			v := read(c)
			opcode, _ := message.Integer(v["opCode"])
			if opcode != 2760124 {
				continue
			}
			data := v["data"].(map[string]any)
			if gameconfig.Number(data["teamId"]) != wantTeam {
				continue
			}
			if wantTeam == 0 && data["team"] != nil {
				t.Fatal("removed player kept old team")
			}
			raw, er := msgpack.Marshal(v)
			if er != nil {
				t.Fatal(er)
			}
			wires[key] = base64.StdEncoding.EncodeToString(raw)
			break
		}
	}
	capture(b, "joinedPush", teamID)
	other(b, "chat", "pull", map[string]any{"roomId": teamWire}, true)
	other(a, "chat", "send", map[string]any{"roomId": teamWire, "content": "真实天空队伍", "contentType": 1}, true)
	write(b, "p")
	for {
		push := read(b)
		opcode, _ := message.Integer(push["opCode"])
		if opcode == 111 {
			raw, _ := msgpack.Marshal(push)
			wires["chatPush"] = base64.StdEncoding.EncodeToString(raw)
			break
		}
	}
	pulled := other(b, "chat", "pull", map[string]any{"roomId": teamWire}, true)
	rawChat, _ := msgpack.Marshal(pulled)
	wires["teamChatPull"] = base64.StdEncoding.EncodeToString(rawChat)
	if len(pulled["data"].(map[string]any)["msgList"].([]any)) != 1 {
		t.Fatal("missing actual team chat")
	}
	call(a, "transferCaptain", map[string]any{"activityId": 805, "targetPlayerId": roles[peer].ID}, true)
	call(a, "kickout", map[string]any{"activityId": 805, "targetPlayerId": roles[peer].ID}, false)
	call(b, "changeController", map[string]any{"activityId": 805, "targetPlayerId": roles[account].ID}, true)
	call(b, "kickout", map[string]any{"activityId": 805, "targetPlayerId": roles[account].ID}, true)
	capture(a, "kickedPush", 0)
	other(a, "chat", "pull", map[string]any{"roomId": teamWire}, false)
	other(a, "chat", "send", map[string]any{"roomId": teamWire, "content": "被踢后", "contentType": 1}, false)
	other(a, "chat", "pull", map[string]any{"roomId": "3-805"}, true)
	c := connect(peer)
	defer c.Close()
	entered := call(c, "enter", obj, true)
	if gameconfig.Number(entered["data"].(map[string]any)["teamId"]) != teamID {
		t.Fatal("reconnect lost team")
	}
	detail := call(c, "getTeamDetail", target, true)["data"].(map[string]any)["team"].(map[string]any)
	if gameconfig.Number(detail["captainId"]) != roles[peer].ID || gameconfig.Number(detail["controllerId"]) != roles[peer].ID || len(detail["members"].([]any)) != 1 {
		t.Fatal("incorrect durable team", detail)
	}
	stage := entered["data"].(map[string]any)["stage"].(map[string]any)
	if gameconfig.Number(stage["timeType"]) != 1 || gameconfig.Number(stage["endMs"]) <= now.UnixMilli() {
		t.Fatal(stage)
	}
	snap, err := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		if gameplay.Get(rs[account], gameplay.Key(4329, 805)) != 1 || gameplay.Get(rs[account], 10329) != 1 {
			t.Fatal("lost display acknowledgements")
		}
		return nil
	})
	_ = snap
	if err != nil {
		t.Fatal(err)
	}
	call(c, "quitTeam", obj, true)
	call(c, "getTeamDetail", target, false)
	if out := os.Getenv("SKY_CHAT_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
