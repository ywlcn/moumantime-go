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
	"sync"
	"testing"
	"time"
)

func TestSkyBattleTakeoverWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-takeover-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 8029), true)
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
	m.registerSkyBattleRooms(reg, world)
	m.registerSkyBattlePresence(reg, world)
	m.registerSkyBattleTakeover(reg, world)
	m.registerSkyBattleOrder(reg, world)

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
	wires := map[string]string{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			if code, ok := message.Integer(v["opCode"]); ok && code == 2760124 {
				raw, _ := msgpack.Marshal(v)
				wires[fmt.Sprintf("push-%d", len(wires))] = base64.StdEncoding.EncodeToString(raw)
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

	made := call(a, "createTeam", map[string]any{"activityId": 805, "teamName": "接管实际队"}, true)["data"].(map[string]any)["team"].(map[string]any)
	teamID := gameconfig.Number(made["teamId"])
	call(b, "applyJoin", map[string]any{"activityId": 805, "teamId": teamID}, true)
	call(a, "agreeJoin", map[string]any{"activityId": 805, "applyPlayerId": roles[peer].ID, "agree": true}, true)
	now = now.Add(24 * time.Hour)
	args := map[string]any{"activityId": 805}
	entry := map[string]any{"activityId": 805, "zoneId": 1, "targetTeamId": 0}
	call(a, "enterRoom", entry, true)
	call(b, "enterRoom", entry, true)
	call(b, "heartBeat", args, true)
	wires["before"] = wires["heartBeat"]
	call(b, "takeoverController", args, false)
	call(a, "leave", args, true)
	now = now.Add(60 * time.Second)
	call(b, "takeoverController", args, false)
	now = now.Add(time.Second)
	call(b, "heartBeat", args, true)
	wires["eligible"] = wires["heartBeat"]
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(peer)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "skyBattle", "op": "takeoverController", "data": args})
	}
	successes := 0
	for i, c := range windows {
		v := response(c, int64(1000+i))
		if v["code"] == nil {
			successes++
			raw, _ := msgpack.Marshal(v)
			wires["takeoverController"] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	if successes != 1 {
		t.Fatal("duplicate takeover", successes)
	}
	order := map[string]any{"activityId": 805, "orderType": 1, "playerOrder": []any{roles[account].ID, roles[peer].ID, int64(0)}}
	call(a, "setBattleOrder", order, false)
	call(b, "setBattleOrder", order, true)
	call(b, "heartBeat", args, true)
	wires["after"] = wires["heartBeat"]
	call(b, "getTeamDetail", map[string]any{"activityId": 805, "teamId": teamID}, true)
	c := connect(peer)
	defer c.Close()
	room := call(c, "enterRoom", entry, true)["data"].(map[string]any)
	if gameconfig.Number(room["myTeam"].(map[string]any)["controlPlayerId"]) != roles[peer].ID {
		t.Fatal("relogin lost takeover")
	}
	call(c, "heartBeat", args, true)
	call(a, "changeController", map[string]any{"activityId": 805, "targetPlayerId": roles[account].ID}, true)
	call(c, "takeoverController", args, false)
	now = now.Add(61 * time.Second)
	call(c, "enterRoom", map[string]any{"activityId": 805, "zoneId": 1, "targetTeamId": teamID}, true)
	call(c, "takeoverController", args, false)
	// Save identity/time as ordinary MessagePack fixture values for the original model.
	for k, v := range map[string]any{"actor": roles[peer].ID, "eligibleTime": now.Add(-61*time.Second).Unix() * 1000} {
		raw, _ := msgpack.Marshal(v)
		wires[k] = base64.StdEncoding.EncodeToString(raw)
	}
	if out := os.Getenv("SKY_TAKEOVER_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
