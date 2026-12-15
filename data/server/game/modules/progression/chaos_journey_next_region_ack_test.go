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

func TestChaosNextRegionAckWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("chaos-next-ack-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 8022), true)
			r.Set(1061, 71)
			r.Set(gameplay.Key(13005, 176052), 2)
			r.Set(gameplay.Key(13005, 101000), 0)
			r.Set(gameplay.Key(2005, 101000), 0)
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
	m.registerChaosJourneyExploreWorld(reg, world)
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

	q := map[string]any{"activityId": int64(818)}
	before := other(a, "activity", "detail", q, true)
	other(a, "role", "updateDt", []any{int64(18326), true}, false)
	entered := other(a, "chaosJourney", "enter", q, true)
	other(b, "chaosJourney", "enter", q, true)
	other(a, "role", "updateDt", []any{int64(18326), true}, false)
	other(a, "chaosJourney", "explore", map[string]any{"activityId": int64(818), "useCnt": int64(1), "maxWonderTid": int64(0), "energyNum": int64(0)}, true)
	awarded := other(a, "chaosJourney", "executeEvent", map[string]any{"activityId": int64(818), "energyNum": int64(1)}, true)
	ack := other(a, "role", "updateDt", []any{int64(18326), true}, true)
	replay := other(a, "role", "updateDt", []any{int64(18326), int64(1)}, true)
	for _, args := range []any{[]any{int64(18326), false}, []any{int64(18326), int64(2)}, []any{int64(18326), 1.5}, []any{int64(118326), true}, []any{int64(81818326), true}} {
		other(a, "role", "updateDt", args, false)
		other(a, "activity", "detail", q, true)
	}
	other(b, "role", "updateDt", []any{int64(18326), true}, false)
	other(a, "chaosJourney", "leave", q, true)
	other(a, "role", "updateDt", []any{int64(18326), true}, false)
	c := connect(account)
	defer c.Close()
	other(c, "role", "updateDt", []any{int64(18326), true}, false)
	other(c, "chaosJourney", "enter", q, true)
	again := other(c, "role", "updateDt", []any{int64(18326), true}, true)
	stored, er := store.LoadOrCreate(account, initial[account])
	if er != nil || gameplay.Get(stored, 18326) != 1 || gameplay.Get(stored, gameplay.Key(13005, 101000)) != 1 || gameplay.Get(stored, gameplay.Key(13005, 176052)) != 1 {
		t.Fatal("ack altered assets", er)
	}
	peerStored, er := store.LoadOrCreate(peer, initial[peer])
	if er != nil || gameplay.Get(peerStored, 18326) != 0 || gameplay.Get(peerStored, gameplay.Key(13005, 101000)) != 0 {
		t.Fatal("cross account", er)
	}
	if file := os.Getenv("CHAOS_NEXT_REGION_ACK_WIRE_OUT"); file != "" {
		raw, _ := json.Marshal(map[string]any{"before": before, "entered": entered, "awarded": awarded, "ack": ack, "replay": replay, "again": again, "frames": wires})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
