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

func TestJoyLifeSkyAchievementWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-achievement-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 5150), r.Account == account)
			r.Set(1061, 1)
			r.Set(gameplay.Key(13005, 101000), 10)
			r.Set(gameplay.Key(2005, 101000), 10)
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

	before := other(a, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	other(a, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": []int64{30101}}, false)
	other(a, "joyLife", "getUserDataForEnterActivity", map[string]any{"activityId": int64(817)}, true)
	entered := other(a, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	claimed := other(a, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": []int64{30101, 30201}}, true)
	var conditionPush map[string]any
	for {
		v := read(a)
		if n, _ := message.Integer(v["opCode"]); n == 1007 {
			conditionPush = v
			break
		}
	}
	for _, ids := range [][]int64{{30101}, {30202}, {30102, 30102}, {99999}, {30102, 99999}} {
		other(a, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": ids}, false)
		other(a, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	}
	other(b, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": []int64{30101}}, false)
	other(b, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": []int64{30201}}, false)
	c := connect(account)
	defer c.Close()
	after := other(c, "activity", "detail", map[string]any{"activityId": int64(817)}, true)
	other(c, "activity", "getConditionRewards", map[string]any{"activityId": int64(817), "idList": []int64{30201}}, false)
	stored, er := store.LoadOrCreate(account, initial[account])
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(stored, gameplay.Key(13005, 101000)) != 12 || gameplay.Get(stored, gameplay.Key(2005, 101000)) != 12 {
		t.Fatal("exact asset gain")
	}
	peerStored, er := store.LoadOrCreate(peer, initial[peer])
	if er != nil || gameplay.Get(peerStored, gameplay.Key(13005, 101000)) != 10 {
		t.Fatal("cross-account grant", er)
	}
	if file := os.Getenv("JOY_SKY_ACHIEVEMENT_WIRE_OUT"); file != "" {
		raw, _ := json.Marshal(map[string]any{"before": before, "entered": entered, "claimed": claimed, "after": after, "push": conditionPush, "frames": wires})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
