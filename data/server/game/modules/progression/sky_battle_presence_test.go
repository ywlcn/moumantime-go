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

func TestSkyBattlePresenceWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-presence-ws-%d", time.Now().UnixNano())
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

	call(a, "createTeam", map[string]any{"activityId": 805, "teamName": "赛场甲"}, true)
	call(b, "createTeam", map[string]any{"activityId": 805, "teamName": "赛场乙"}, true)
	call(a, "getZoneList", map[string]any{"activityId": 805}, true)
	listArgs := map[string]any{"activityId": 805, "zoneId": 1, "timeId": 3}
	pre := call(a, "getRoomList", listArgs, true)["data"].(map[string]any)
	if len(pre["roomList"].([]any)) != 0 {
		t.Fatal("rooms before formation closure")
	}
	now = now.Add(24 * time.Hour)
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(peer)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "skyBattle", "op": "getRoomList", "data": listArgs})
	}
	roomID := int64(0)
	for i, c := range windows {
		v := response(c, int64(1000+i))
		if v["code"] != nil {
			t.Fatal(v)
		}
		rows := v["data"].(map[string]any)["roomList"].([]any)
		if len(rows) != 1 {
			t.Fatal(rows)
		}
		id, _ := message.Integer(rows[0].(map[string]any)["roomId"])
		if roomID == 0 {
			roomID = id
		}
		if id != roomID {
			t.Fatal("concurrent assignment changed room")
		}
	}
	call(a, "getRoomList", listArgs, true)
	detailArgs := map[string]any{"activityId": 805, "zoneId": 1, "timeId": 3, "roomId": roomID}
	detail := call(a, "getRoomDetail", detailArgs, true)["data"].(map[string]any)
	if detail["settled"] != false || len(detail["teamList"].([]any)) != 2 {
		t.Fatal(detail)
	}
	call(a, "getRoomDetail", map[string]any{"activityId": 805, "zoneId": 2, "timeId": 3, "roomId": roomID}, false)
	call(a, "getRoomList", map[string]any{"activityId": 805, "zoneId": 1, "timeId": 4}, false)
	entry := map[string]any{"activityId": 805, "zoneId": 0, "targetTeamId": 0}
	call(a, "heartBeat", map[string]any{"activityId": 805}, false)
	for i, socket := range windows {
		write(socket, map[string]any{"": int64(2000 + i), "mod": "skyBattle", "op": "enterRoom", "data": entry})
	}
	for i, socket := range windows {
		v := response(socket, int64(2000+i))
		if v["code"] != nil {
			t.Fatal(v)
		}
		data := v["data"].(map[string]any)
		if gameconfig.Number(data["roomId"]) != roomID || data["spectating"] != false || data["myTeam"] == nil || len(data["otherTeams"].([]any)) != 1 {
			t.Fatal("presence mismatch", data)
		}
	}
	room := call(a, "enterRoom", entry, true)["data"].(map[string]any)
	myTeam := room["myTeam"].(map[string]any)
	teamID := myTeam["teamBaseInfo"].(map[string]any)["teamId"]
	call(a, "heartBeat", map[string]any{"activityId": 805}, true)
	call(a, "leave", map[string]any{"activityId": 805}, true)
	call(a, "leave", map[string]any{"activityId": 805}, true)
	call(a, "heartBeat", map[string]any{"activityId": 805}, false)
	call(a, "enterRoom", map[string]any{"activityId": 805, "zoneId": 2, "targetTeamId": 0}, false)
	spectate := call(b, "enterRoom", map[string]any{"activityId": 805, "zoneId": 1, "targetTeamId": teamID}, true)["data"].(map[string]any)
	if spectate["myTeam"] != nil || spectate["spectating"] != true {
		t.Fatal("spectator has self authority", spectate)
	}
	wires["spectator"] = wires["enterRoom"]
	hb := call(b, "heartBeat", map[string]any{"activityId": 805}, true)["data"].(map[string]any)
	if gameconfig.Number(hb["controllerId"]) != 0 {
		t.Fatal("spectator controller", hb)
	}
	c := connect(account)
	defer c.Close()
	call(c, "getRoomDetail", detailArgs, true)
	call(c, "enterRoom", entry, true)
	call(c, "heartBeat", map[string]any{"activityId": 805}, true)
	if out := os.Getenv("SKY_PRESENCE_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
