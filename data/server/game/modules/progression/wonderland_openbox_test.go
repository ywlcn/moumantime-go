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

func TestWonderlandOpenBoxWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-box-ws-%d", time.Now().UnixNano())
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
			r.Set(gameplay.Key(13005, 170120), 500)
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

	number := func(v any) int64 { n, _ := message.Integer(v); return n }
	call(a, "enterActivity", map[string]any{"activityId": 819}, true)
	call(b, "enterActivity", map[string]any{"activityId": 819}, true)
	move := func(p gameplay.WonderlandPosition) map[string]any {
		return map[string]any{"activityId": 819, "isLandId": 1, "position": p}
	}
	tiles := map[gameplay.WonderlandPosition]int64{}
	for _, row := range cfg.Tables["WonderlandIsland"] {
		if row.N("activity_type") == 251 && row.N("mapId") == 1 && row.N("id") == 1 {
			raw, _ := row["mapParam"].(string)
			for _, v := range strings.Split(raw, "|") {
				p := strings.Split(v, "=")
				var x, y, k int64
				fmt.Sscanf(p[0], "%d,%d", &x, &y)
				fmt.Sscanf(p[1], "%d", &k)
				tiles[gameplay.WonderlandPosition{X: x, Y: y}] = k
			}
		}
	}
	var cells []any
	for n := 0; n < 300; n++ {
		v := call(a, "getUserData", map[string]any{"activityId": 819}, true)["data"].(map[string]any)
		floor := v["floor"].(map[string]any)
		ud := v["userData"].(map[string]any)
		p := ud["position"].(map[string]any)
		start := gameplay.WonderlandPosition{X: number(p["x"]), Y: number(p["y"])}
		known := map[gameplay.WonderlandPosition]bool{}
		walk := map[gameplay.WonderlandPosition]bool{}
		for _, value := range floor["islands"].([]any) {
			island := value.(map[string]any)
			if number(island["isLandId"]) != 1 {
				continue
			}
			for _, value := range island["lattice"].([]any) {
				cell := value.(map[string]any)
				p := cell["position"].(map[string]any)
				pos := gameplay.WonderlandPosition{X: number(p["x"]), Y: number(p["y"])}
				known[pos] = true
				walk[pos] = number(cell["finishFlag"]) == 1
			}
		}
		queue := []gameplay.WonderlandPosition{start}
		seen := map[gameplay.WonderlandPosition]bool{start: true}
		found := false
		var stand, target gameplay.WonderlandPosition
		for len(queue) > 0 && !found {
			p := queue[0]
			queue = queue[1:]
			for _, d := range []gameplay.WonderlandPosition{{X: 0, Y: -1}, {X: -1, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}} {
				q := gameplay.WonderlandPosition{X: p.X + d.X, Y: p.Y + d.Y}
				if tiles[q] == 3 && !known[q] {
					stand, target, found = p, q, true
					break
				}
				if !seen[q] && (tiles[q] == 1 || tiles[q] == 2 || tiles[q] == 4 || walk[q]) {
					seen[q] = true
					queue = append(queue, q)
				}
			}
		}
		if !found {
			t.Fatal("no frontier")
		}
		call(a, "move", move(stand), true)
		result := call(a, "explore", map[string]any{"activityId": 819, "position": target, "eventId": nil, "autoFlag": nil}, true)["data"].(map[string]any)
		cells = result["exploreResult"].(map[string]any)["lattices"].([]any)
		if len(cells) == 24 {
			wires["generate"] = wires["explore"]
			break
		}
	}
	if len(cells) != 24 {
		t.Fatal("no generated box group")
	}
	pos := func(i int) gameplay.WonderlandPosition {
		p := cells[i].(map[string]any)["position"].(map[string]any)
		return gameplay.WonderlandPosition{X: number(p["x"]), Y: number(p["y"])}
	}
	call(a, "getUserData", map[string]any{"activityId": 819}, true)
	wires["floor.before"] = wires["getUserData"]
	call(a, "move", move(pos(7)), true)
	call(b, "move", move(pos(7)), true)
	request := func(i int) map[string]any {
		return map[string]any{"activityId": 819, "islandId": 1, "position": pos(i), "autoFlag": false}
	}
	call(a, "openBox", request(7), true)
	wires["open.first"] = wires["openBox"]
	c := connect(account)
	defer c.Close()
	denied := call(c, "openBox", request(7), false)
	raw, _ := msgpack.Marshal(denied)
	wires["denied"] = base64.StdEncoding.EncodeToString(raw)
	begin := len(pushes)
	call(b, "getUserData", map[string]any{"activityId": 819}, true)
	call(b, "getUserData", map[string]any{"activityId": 819}, true)
	observed := 0
	for _, p := range pushes[begin:] {
		if number(p["opCode"]) != 28869 {
			continue
		}
		data := p["data"].(map[string]any)
		items := data["lattices"].([]any)
		if len(items) != 1 {
			continue
		}
		cell := items[0].(map[string]any)
		event, ok := cell["event"].(map[string]any)
		if !ok || number(event["eventId"]) != 5 || number(cell["finishFlag"]) != 1 {
			continue
		}
		at := cell["position"].(map[string]any)
		if number(at["x"]) != pos(7).X || number(at["y"]) != pos(7).Y {
			continue
		}
		if number(event["box"].(map[string]any)["userId"]) != roles[account].ID {
			t.Fatal("wrong opener")
		}
		observed++
		raw, _ := msgpack.Marshal(p)
		wires["box.push"] = base64.StdEncoding.EncodeToString(raw)
	}
	if observed != 1 {
		t.Fatal("observer first box events", observed)
	}
	call(b, "openBox", request(7), false)
	call(b, "openBox", request(1), true)
	call(b, "openBox", request(13), false)
	call(a, "openBox", request(6), true)
	wires["open.second"] = wires["openBox"]
	call(a, "openBox", request(8), false)
	call(c, "getUserData", map[string]any{"activityId": 819}, true)
	wires["reopen"] = wires["getUserData"]
	if out := os.Getenv("WONDER_OPENBOX_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
