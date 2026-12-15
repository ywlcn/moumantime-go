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

func TestWonderlandLightWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-light-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	initial[world] = func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			if r.Account == world {
				continue
			}
			r.Set(gameplay.Key(2004, 6160), true)
			r.Set(1061, 1)
			r.Set(gameplay.Key(13005, 170120), 100)
			r.Set(gameplay.Key(13005, 101000), 0)
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
		}
		union := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{777: {ID: 777, Members: map[int64]gameplay.UnionMember{roles[account].ID: {ID: roles[account].ID, Account: account}, roles[peer].ID: {ID: roles[peer].ID, Account: peer}}}}}
		roles[world].Data = map[string]json.RawMessage{}
		roles[world].Data["unions"], _ = json.Marshal(union)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerWonderlandFoundation(reg, world)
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
	pushes := []map[string]any{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == -3 {
				pushes = append(pushes, v)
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
	wires := map[string]string{}
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		mod := "wonderland"
		if op == "recoverItem" {
			mod = "item"
		}
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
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

	call(a, "enterActivity", map[string]any{"activityId": 819}, true)
	wires["enter.first"] = wires["enterActivity"]
	call(b, "enterActivity", map[string]any{"activityId": 819}, true)
	move := func(x, y int64) map[string]any {
		return map[string]any{"activityId": 819, "isLandId": 1, "position": map[string]any{"x": x, "y": y}}
	}
	for _, s := range [][4]int64{{25, 15, 25, 14}, {25, 14, 24, 14}, {25, 14, 26, 14}, {24, 14, 24, 13}, {24, 14, 23, 14}, {23, 14, 23, 13}} {
		call(a, "move", move(s[0], s[1]), true)
		call(a, "explore", map[string]any{"activityId": 819, "position": map[string]any{"x": s[2], "y": s[3]}, "eventId": nil, "autoFlag": nil}, true)
	}
	wires["lamp"] = wires["explore"]
	call(b, "move", move(23, 14), true)
	c := connect(account)
	defer c.Close()
	ps := []any{}
	for _, p := range [][2]int64{{23, 13}, {23, 12}, {22, 13}, {23, 14}, {24, 13}} {
		ps = append(ps, map[string]any{"x": p[0], "y": p[1]})
	}
	request := map[string]any{"activityId": 819, "islandId": 1, "position": map[string]any{"x": 23, "y": 13}, "lightPositions": ps, "autoFlag": false}
	call(b, "doEventLight", request, false)
	request["autoFlag"] = true
	call(a, "doEventLight", request, false)
	request["autoFlag"] = false
	request["lightPositions"] = append(ps[:4:4], ps[0])
	call(a, "doEventLight", request, false)
	request["lightPositions"] = ps
	call(a, "doEventLight", request, true)
	denied := call(c, "doEventLight", request, false)
	raw, _ := msgpack.Marshal(denied)
	wires["denied"] = base64.StdEncoding.EncodeToString(raw)
	call(c, "getUserData", map[string]any{"activityId": 819}, true)
	wires["reopen"] = wires["getUserData"]
	// Drain the real same-alliance observer through a response barrier. Exactly
	// one committed lamp update must reach this independently entered session.
	start := len(pushes)
	call(b, "getUserData", map[string]any{"activityId": 819}, true)
	// Gateway drains notifications after the response; a second request places
	// its response behind that drain without relying on timing sleeps.
	call(b, "getUserData", map[string]any{"activityId": 819}, true)
	lampPushes := 0
	number := func(v any) int64 { n, _ := message.Integer(v); return n }
	for _, p := range pushes[start:] {
		data, ok := p["data"].(map[string]any)
		if !ok {
			continue
		}
		cells, ok := data["lattices"].([]any)
		if !ok || len(cells) != 3 {
			continue
		}
		first := cells[0].(map[string]any)
		event := first["event"].(map[string]any)
		if number(event["eventId"]) != 7 {
			continue
		}
		if number(p["opCode"]) != 28869 {
			t.Fatal("wrong lattice opcode")
		}
		total := int64(0)
		for _, r := range cfg.Tables["WonderlandIsland"] {
			if r.N("activity_type") == 251 && r.N("mapId") == 1 && r.N("id") == 1 {
				raw, _ := r["mapParam"].(string)
				for _, v := range strings.Split(raw, "|") {
					if strings.HasSuffix(v, "=3") {
						total++
					}
				}
			}
		}
		if total == 0 || number(data["exploreProgress"]) != 8000/total {
			t.Fatal("light progress")
		}
		for i, want := range [][3]int64{{23, 13, 7}, {23, 12, 10}, {22, 13, 4}} {
			cell := cells[i].(map[string]any)
			p := cell["position"].(map[string]any)
			ev := cell["event"].(map[string]any)
			if number(p["x"]) != want[0] || number(p["y"]) != want[1] || number(ev["eventId"]) != want[2] {
				t.Fatal("light push lattice mismatch")
			}
		}
		if number(first["finishFlag"]) != 1 || number(data["floorId"]) != 1 || number(data["islandId"]) != 1 || number(data["keyNum"]) != 0 || number(data["exploreProgress"]) <= 0 {
			t.Fatal("invalid light push")
		}
		lampPushes++
		raw, _ := msgpack.Marshal(p)
		wires["light.push"] = base64.StdEncoding.EncodeToString(raw)
	}
	if lampPushes != 1 {
		t.Fatalf("observer committed light updates %d", lampPushes)
	}
	if out := os.Getenv("WONDER_LIGHT_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
