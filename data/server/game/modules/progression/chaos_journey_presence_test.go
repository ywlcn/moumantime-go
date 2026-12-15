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

func TestChaosJourneyPresenceWebSockets(t *testing.T) {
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
			r.Set(gameplay.Key(2004, 8022), true)
			r.Set(gameplay.Key(13005, 176052), 2)
			r.Set(gameplay.Key(13005, 101000), 2)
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
	m.registerChaosJourneyExplore(reg)
	m.registerChaosJourneyProgress(reg)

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
		write(c, map[string]any{"": seq, "mod": "chaosJourney", "op": op, "data": data})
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

	q := map[string]any{"activityId": 818}
	explore := map[string]any{"activityId": 818, "useCnt": 1, "maxWonderTid": 0, "energyNum": 0}
	claim := map[string]any{"activityId": 818, "energyNum": 1}
	move := map[string]any{"activityId": 818, "regionId": 2, "consumeProp": true}
	call(a, "enter", q, true)
	call(b, "enter", q, true)
	v := call(a, "enter", q, true)["data"].(map[string]any)["playerInfo"].(map[string]any)
	foundPeer := false
	for _, raw := range v["regionPlayers"].([]any) {
		id, _ := message.Integer(raw.(map[string]any)["playerId"])
		if id == roles[peer].ID {
			foundPeer = true
		}
		if id == roles[account].ID {
			t.Fatal("snapshot includes self")
		}
	}
	if !foundPeer {
		t.Fatal("missing actual peer", v)
	}
	wires["presence"] = wires["enter"]
	call(a, "goRegion", map[string]any{"activityId": 818, "regionId": 2, "consumeProp": false}, false)
	call(a, "goRegion", move, true)
	other := call(b, "enter", q, true)["data"].(map[string]any)["playerInfo"].(map[string]any)
	for _, raw := range other["regionPlayers"].([]any) {
		id, _ := message.Integer(raw.(map[string]any)["playerId"])
		if id == roles[account].ID {
			t.Fatal("old region retained moving actor")
		}
	}
	call(a, "goRegion", move, false)
	call(a, "explore", explore, true)
	call(a, "executeEvent", claim, true)
	call(a, "logPersonal", q, true)
	call(b, "leave", q, true)
	call(b, "enter", map[string]any{"activityId": 817}, false)
	call(a, "enter", q, true)
	call(b, "logPersonal", q, true)
	call(a, "logPersonal", q, true)

	if p := os.Getenv("CHAOS_PRESENCE_WIRE"); p != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_ = pushCount
	_ = floorPushCount
}
