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

func TestSkyBattleRosterWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-fight-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 8029), true)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			if r.Account == account {
				r.Set(gameplay.Key(2022, 102001), 30)
			}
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
	m.registerSkyBattleFloor(reg, world)
	m.registerSkyBattleFight(reg, world)
	m.registerSkyBattleSettle(reg, world)
	m.registerSkyBattleRoster(reg, world)
	m.registerFightReplay(reg, world)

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
	gw := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer server.Close()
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
	pushCount := 0
	floorPushCount := 0
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == -3 {
				code, _ := message.Integer(v["opCode"])
				if code == 2760125 {
					floorPushCount++
					raw, _ := msgpack.Marshal(v)
					wires["floorSync"] = base64.StdEncoding.EncodeToString(raw)
				}
				if code == 2760126 {
					raw, _ := msgpack.Marshal(v)
					wires["floorChange"] = base64.StdEncoding.EncodeToString(raw)
				}
				if code == 2760121 {
					pushCount++
					raw, _ := msgpack.Marshal(v)
					wires["fightNotify"] = base64.StdEncoding.EncodeToString(raw)
				}
			}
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

	call(a, "createTeam", map[string]any{"activityId": 805, "teamName": "层数实际甲"}, true)
	call(b, "createTeam", map[string]any{"activityId": 805, "teamName": "层数实际乙"}, true)
	now = now.Add(24 * time.Hour)
	args := map[string]any{"activityId": 805}
	entered := call(a, "enter", args, true)["data"].(map[string]any)
	roomID := gameconfig.Number(entered["battleRoomId"])
	if roomID == 0 {
		t.Fatal("missing actual enter room")
	}

	now = now.Add(48*time.Hour + time.Second)
	entered = call(a, "enter", args, true)["data"].(map[string]any)
	roomID = gameconfig.Number(entered["battleRoomId"])
	if roomID == 0 {
		t.Fatal("missing final room")
	}
	entryArgs := map[string]any{"activityId": 805, "zoneId": 0, "targetTeamId": 0}
	call(a, "enterRoom", entryArgs, true)
	view := call(b, "enterRoom", entryArgs, true)["data"].(map[string]any)
	target := gameconfig.Number(view["myTeam"].(map[string]any)["teamBaseInfo"].(map[string]any)["teamId"])
	call(a, "fight", map[string]any{"activityId": 805, "targetTeamId": 0}, false)
	clients := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		clients = append(clients, c)
		defer c.Close()
	}
	for _, c := range clients {
		write(c, map[string]any{"": int64(100), "mod": "skyBattle", "op": "fight", "data": map[string]any{"activityId": 805, "targetTeamId": target}})
	}
	successes := 0
	var fight map[string]any
	for _, c := range clients {
		v := response(c, 100)
		if v["code"] == nil {
			successes++
			fight = v
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent fight successes %d", successes)
	}
	raw, _ := msgpack.Marshal(fight)
	wires["fight"] = base64.StdEncoding.EncodeToString(raw)
	f := fight["data"].(map[string]any)
	reportIDs := f["reportIds"].([]any)
	if len(reportIDs) != 1 {
		t.Fatal("1v1 reports", reportIDs)
	}
	seq++
	write(a, map[string]any{"": seq, "mod": "fightReplay", "op": "queryReplay", "data": map[string]any{"uuid": reportIDs[0]}})
	replay := response(a, seq)
	if replay["code"] != nil {
		t.Fatal(replay)
	}
	raw, _ = msgpack.Marshal(replay)
	wires["queryReplay"] = base64.StdEncoding.EncodeToString(raw)
	reports := call(a, "battleReport", args, true)["data"].(map[string]any)
	if gameconfig.Number(reports["unreadCount"]) != 1 {
		t.Fatal(reports)
	}
	call(a, "getFeaturedReport", map[string]any{"activityId": 805, "zoneId": 1, "timeId": 5}, true)
	call(a, "markBattleReportRead", map[string]any{"activityId": 805, "reportTimes": []any{f["time"]}, "markAll": false}, true)
	c := connect(account)
	defer c.Close()
	r := call(c, "battleReport", args, true)["data"].(map[string]any)
	if gameconfig.Number(r["unreadCount"]) != 0 {
		t.Fatal("read lost", r)
	}
	peerReport := call(b, "battleReport", args, true)["data"].(map[string]any)
	if gameconfig.Number(peerReport["unreadCount"]) != 1 {
		t.Fatal("other read altered", peerReport)
	}
	call(a, "fight", map[string]any{"activityId": 805, "targetTeamId": target}, false)
	call(a, "enterRoom", entryArgs, true)
	now = now.Add(21 * time.Second)
	firstWire := wires["fight"]
	call(a, "fight", map[string]any{"activityId": 805, "targetTeamId": target}, true)
	wires["secondFight"] = wires["fight"]
	wires["fight"] = firstWire
	v2 := call(a, "enterRoom", entryArgs, true)["data"].(map[string]any)
	if gameconfig.Number(v2["floor"]) != 2 {
		t.Fatal("second actual win did not ascend", v2)
	}
	call(b, "enterRoom", entryArgs, true)
	if floorPushCount == 0 {
		t.Fatal("missing floor team sync")
	}
	if pushCount == 0 {
		t.Fatal("missing real fight notification")
	}
	now = now.Add(24 * time.Hour)
	final := call(a, "getRoomSettle", map[string]any{"activityId": 805, "roomId": 0, "timeId": 5}, true)["data"].(map[string]any)
	if gameconfig.Number(final["mySettleRank"]) != 1 {
		t.Fatal("winner", final)
	}
	call(a, "getRoomSettle", map[string]any{"activityId": 805, "roomId": 0, "timeId": 5}, true)
	call(b, "getRoomSettle", map[string]any{"activityId": 805, "roomId": 0, "timeId": 5}, true)

	roster := call(a, "getRoster", map[string]any{"activityId": 805, "rosterId": 0}, true)["data"].(map[string]any)
	if len(roster["sessionList"].([]any)) != 1 {
		t.Fatal("actual roster", roster)
	}
	call(a, "getRoster", map[string]any{"activityId": 805, "rosterId": 999999}, false)
	call(a, "worship", map[string]any{"activityId": 805}, true)
	call(a, "worship", map[string]any{"activityId": 805}, false)
	call(b, "worship", map[string]any{"activityId": 805}, true)
	if dest := os.Getenv("SKY_ROSTER_WIRE"); dest != "" {
		data, _ := json.MarshalIndent(wires, "", "  ")
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
