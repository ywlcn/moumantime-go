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

func TestSkyBattleFinalPublicWebSockets(t *testing.T) {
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
	for i := 0; i < 8; i++ {
		acc := fmt.Sprintf("%s-extra%d", prefix, i)
		initial[acc] = func() *storage.Role { return user.Initial(acc) }
	}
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
	m.registerSkyBattleGuess(reg, world)
	m.registerActivities(reg)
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
		module, operation := "skyBattle", op
		if op == "activity.detail" {
			module, operation = "activity", "detail"
		}
		write(c, map[string]any{"": seq, "mod": module, "op": operation, "data": data})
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

	call(a, "createTeam", map[string]any{"activityId": 805, "teamName": "guessA"}, true)
	call(b, "createTeam", map[string]any{"activityId": 805, "teamName": "guessB"}, true)
	for i := 0; i < 8; i++ {
		peer := connect(fmt.Sprintf("%s-extra%d", prefix, i))
		defer peer.Close()
		call(peer, "createTeam", map[string]any{"activityId": 805, "teamName": fmt.Sprintf("guess%d", i)}, true)
	}
	now = now.Add(24 * time.Hour)
	call(a, "enter", map[string]any{"activityId": 805}, true)
	now = time.Date(2026, 10, 22, 16, 1, 0, 0, time.UTC)
	call(a, "activity.detail", map[string]any{"activityId": 805}, true)
	q := map[string]any{"activityId": 805, "round": 1}
	v := call(a, "getGuess", q, true)["data"].(map[string]any)
	rows := v["candidateTeams"].([]any)
	if len(rows) < 3 {
		t.Fatal("need actual qualified teams", v)
	}
	picks := []int64{}
	for _, row := range rows[:3] {
		picks = append(picks, gameconfig.Number(row.(map[string]any)["teamId"]))
	}
	call(a, "setGuess", map[string]any{"activityId": 805, "round": 1, "guessTeamIds": []int64{picks[0], picks[0], picks[1]}}, false)
	call(a, "setGuess", map[string]any{"activityId": 805, "round": 1, "guessTeamIds": picks}, true)
	now = now.Add(time.Hour)
	call(a, "setGuess", map[string]any{"activityId": 805, "round": 1, "guessTeamIds": picks}, false)
	now = time.Date(2026, 10, 23, 16, 1, 0, 0, time.UTC)
	v = call(a, "getGuess", q, true)["data"].(map[string]any)
	if gameconfig.Number(v["resultTier"]) != 3 {
		t.Fatal("matching actual frozen podium", v)
	}
	call(a, "guessReward", q, true)
	call(a, "guessReward", q, false)
	call(b, "guessReward", q, false)
	c := connect(account)
	defer c.Close()
	call(c, "getGuess", q, true)
	_ = pushCount
	_ = floorPushCount
	if dest := os.Getenv("SKY_FINAL_PUBLIC_WIRE"); dest != "" {
		data, _ := json.MarshalIndent(wires, "", "  ")
		if err := os.WriteFile(dest, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
