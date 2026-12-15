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

func TestJoyLifeSkyLotteryDataWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-lottery-data-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	testServerID := int64(time.Now().UnixNano()%100000000 + 1)
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 5150), true)
			r.Set(1061, testServerID)
			r.Set(gameplay.Key(13005, 101000), 12)
			r.Set(gameplay.Key(2005, 101000), 12)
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
	m.registerJoyLifeSkyTreasure(reg)
	m.registerChat(reg)
	m.registerJoyLifePractice(reg)
	m.registerActivities(reg)
	m.registerConsumables(reg)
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

	observe := func(c *websocket.Conn) map[string]any {
		v := other(c, "lottery", "getDataValue", map[string]any{"activityId": int64(817)}, true)
		typ, ok := message.Integer(v["data"].(map[string]any)["userData"].(map[string]any)["type"])
		if !ok || typ != 8 || v["changed"] != nil {
			t.Fatal("fixed pool or mutation", v)
		}
		return v
	}
	observedBefore := observe(a)
	for _, bad := range []any{map[string]any{"activityId": 816}, map[string]any{"activityId": 817.5}, map[string]any{"activityId": 817, "type": 8}, map[string]any{}} {
		other(a, "lottery", "getDataValue", bad, false)
		observe(a)
	}
	untouched, er := store.LoadOrCreate(account, initial[account])
	if er != nil || len(untouched.Data["joy-sky:treasure"]) != 0 {
		t.Fatal("query created receipt", er)
	}
	if _, er = e.JoyLifeSkyTreasureScope(untouched); !gameplay.IsRefusal(er) {
		t.Fatal("query entered activity", er)
	}
	before := other(a, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	other(a, "lottery", "draw", map[string]any{"activityId": int64(817), "drawCount": int64(1)}, false)
	other(a, "joyLife", "getUserDataForEnterActivity", map[string]any{"activityId": int64(817)}, true)
	other(b, "joyLife", "getUserDataForEnterActivity", map[string]any{"activityId": int64(817)}, true)
	empty := other(b, "chat", "pull", map[string]any{"roomId": "1005-817"}, true)
	var ordinary map[string]any
	for i := 0; i < 9; i++ {
		ordinary = other(a, "lottery", "draw", map[string]any{"activityId": int64(817), "drawCount": int64(1)}, true)
		if ordinary["data"].(map[string]any)["bigReward"] != false {
			t.Fatal("ordinary flag")
		}
	}
	for _, arg := range []any{map[string]any{"activityId": int64(817), "drawCount": int64(0)}, map[string]any{"activityId": int64(817), "drawCount": int64(2)}, map[string]any{"activityId": int64(817), "drawCount": 1.5}, map[string]any{"activityId": int64(816), "drawCount": int64(1)}, map[string]any{"activityId": int64(817), "drawCount": int64(1), "reward": "177106=99"}} {
		other(a, "lottery", "draw", arg, false)
		other(a, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	}
	c := connect(account)
	defer c.Close()
	big := other(c, "lottery", "draw", map[string]any{"activityId": int64(817), "drawCount": int64(1)}, true)
	if big["data"].(map[string]any)["bigReward"] != true || big["data"].(map[string]any)["reward"] != "177106=3" {
		t.Fatal("relogin pity")
	}
	observedAfter := observe(c)
	observe(b)
	broadcast := other(b, "chat", "pull", map[string]any{"roomId": "1005-817"}, true)
	other(b, "chat", "send", map[string]any{"roomId": "1005-817", "content": "1|177106=999", "contentType": int64(1)}, false)
	after := other(c, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	stored, er := store.LoadOrCreate(account, initial[account])
	if er != nil || gameplay.Get(stored, gameplay.Key(13005, 101000)) != 2 || gameplay.Get(stored, gameplay.Key(13005, 177106)) != 12 {
		t.Fatal("exact earned assets", er)
	}
	peerStored, er := store.LoadOrCreate(peer, initial[peer])
	if er != nil || gameplay.Get(peerStored, gameplay.Key(13005, 101000)) != 12 || gameplay.Get(peerStored, gameplay.Key(13005, 177106)) != 0 {
		t.Fatal("cross-account assets", er)
	}
	for i := 0; i < 2; i++ {
		other(c, "lottery", "draw", map[string]any{"activityId": int64(817), "drawCount": int64(1)}, true)
	}
	other(c, "lottery", "draw", map[string]any{"activityId": int64(817), "drawCount": int64(1)}, false)
	other(c, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	for _, key := range []int64{1061, gameplay.Key(2004, 5150)} {
		_, er := store.Transaction(peer, initial[peer], func(r *storage.Role) error { r.Set(key, 0); return nil })
		if er != nil {
			t.Fatal(er)
		}
		other(b, "lottery", "getDataValue", map[string]any{"activityId": 817}, false)
		observe(c)
		_, er = store.Transaction(peer, initial[peer], func(r *storage.Role) error {
			if key == 1061 {
				r.Set(key, testServerID)
			} else {
				r.Set(key, true)
			}
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		observe(b)
	}
	if file := os.Getenv("JOY_SKY_LOTTERY_DATA_WIRE_OUT"); file != "" {
		raw, _ := json.Marshal(map[string]any{"observedBefore": observedBefore, "observedAfter": observedAfter, "before": before, "ordinary": ordinary, "big": big, "after": after, "empty": empty, "broadcast": broadcast, "frames": wires})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
