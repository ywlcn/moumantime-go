package progression

import (
	"bytes"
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

func TestSixCampAutoSpeedWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("six-reports-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, a := range []string{account, peer} {
			// Independent accounts receive only test funding, no completion or reward state.
			rs[a].Set(gameplay.Key(13005, 101000), 1000)
			rs[a].Set(gameplay.Key(2004, 1034), true)
			rs[a].Set(gameplay.Key(2021, 1), 101)
			rs[a].Set(gameplay.Key(55099, 1), 10000)
		}
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Leader: rs[account].ID, Members: map[int64]gameplay.UnionMember{rs[account].ID: {ID: rs[account].ID, Account: account}, rs[peer].ID: {ID: rs[peer].ID, Account: peer}}}}}
		raw, er := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	m.registerSixCampAutoSummon(reg, world)
	m.registerSixCampAutoSpeed(reg, world)
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampHome(reg, world)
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
	defer func() { server.Close(); handlers.Wait() }()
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
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "sixCamp", "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatalf("%s: %+v", op, v)
		}
		return v
	}
	entry := map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1}
	args := map[string]any{"activityId": 812}
	call(a, "enter", entry, true)
	call(b, "enter", entry, true)
	data := func(v map[string]any) map[string]any { return v["data"].(map[string]any) }
	call(a, "syncPower", args, true)
	now = now.Add(10 * time.Minute)
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		defer c.Close()
		windows = append(windows, c)
		write(c, map[string]any{"": int64(1000 + i), "mod": "sixCamp", "op": "setAutoSummon", "data": map[string]any{"activityId": 812, "soldierType": 1, "auto": true}})
	}
	for i, c := range windows {
		if v := response(c, int64(1000+i)); v["code"] != nil {
			t.Fatal(v)
		}
	}
	current, err := store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, 21147) != 0 || gameplay.Get(current, gameplay.Key(19147, 1)) != 10 || gameplay.Get(current, gameplay.Key(31147, 1)) == 0 {
		t.Fatal("automatic summon did not consume natural reserves")
	}
	call(a, "setAutoSummon", map[string]any{"activityId": 812, "soldierType": 1, "auto": false}, true)
	call(a, "setAutoMove", map[string]any{"activityId": 812, "soldierType": 1, "auto": false}, true)
	call(a, "setAutoMove", map[string]any{"activityId": 812, "soldierType": 1, "auto": true}, false)
	now = now.Add(time.Minute)
	call(b, "ping", entry, true)
	current, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, 21147) != 1 || gameplay.Get(current, gameplay.Key(19147, 1)) != 10 {
		t.Fatal("disabled automatic still consumed reserves")
	}
	call(a, "setAutoSummon", map[string]any{"activityId": 812, "soldierType": 1, "auto": 1}, false)
	call(a, "setAutoSummon", map[string]any{"activityId": 812, "soldierType": 99, "auto": true}, false)
	a.Close()
	a2 := connect(account)
	defer a2.Close()
	call(a2, "enter", entry, true)
	call(a2, "setAutoSummon", map[string]any{"activityId": 812, "soldierType": 1, "auto": true}, true)
	current, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, gameplay.Key(19147, 1)) != 11 || gameplay.Get(current, 21147) != 0 {
		t.Fatal("reconnect automatic lost state")
	}
	near := func(a, b gameconfig.Row) bool {
		dx, dy := b.N("x")-a.N("x"), b.N("y")-a.N("y")
		return (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (a.N("y")%2 == 0 && dx == -1) || (a.N("y")%2 != 0 && dx == 1)))
	}
	home := gameplay.Get(current, gameplay.Key(44147, 1))
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	var route []int64
	for len(queue) > 0 && route == nil {
		path := queue[0]
		queue = queue[1:]
		for _, tile := range cfg.Tables["SixCampTile"] {
			id := tile.N("tid")
			if tile.N("mapType") != 1 || seen[id] || !near(cfg.Get("SixCampTile", path[len(path)-1]), tile) {
				continue
			}
			next := append(append([]int64{}, path...), id)
			if gameplay.Get(current, gameplay.Key(38147, id)) == gameplay.Get(current, 26147) {
				seen[id] = true
				queue = append(queue, next)
			} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
				route = next
				break
			}
		}
	}
	if route == nil {
		t.Fatal("no actual target")
	}
	raw := []any{}
	for _, id := range route {
		raw = append(raw, id)
	}
	call(a2, "move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": []any{}}, false)
	for i, c := range windows {
		write(c, map[string]any{"": int64(2000 + i), "mod": "sixCamp", "op": "autoSpeedUp", "data": map[string]any{"activityId": 812, "autoSpeedUp": false, "count": 1000, "maxMoveTime": 10}})
	}
	wins := 0
	for i, c := range windows {
		if response(c, int64(2000+i))["code"] == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal("speed escrow concurrent cap failure", wins)
	}
	call(a2, "backAutoSpeedUp", args, true)
	call(a2, "autoSpeedUp", map[string]any{"activityId": 812, "autoSpeedUp": true, "count": 10, "maxMoveTime": 10}, true)
	call(a2, "autoSpeedUp", map[string]any{"activityId": 812, "autoSpeedUp": true, "count": 0, "maxMoveTime": 11}, false)
	call(a2, "autoSpeedUp", map[string]any{"activityId": 812, "autoSpeedUp": 1, "count": 0, "maxMoveTime": 10}, false)
	moving := data(call(a2, "move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw}, true))
	now = now.Add(time.Minute)
	call(b, "ping", entry, true)
	call(a2, "setAutoMove", map[string]any{"activityId": 812, "soldierType": 1, "auto": true}, true)
	reverse := []any{}
	for i := len(route) - 1; i >= 0; i-- {
		reverse = append(reverse, route[i])
	}
	returnRequest := map[string]any{"activityId": 812, "soldierType": 1, "pathList": reverse, "homePathList": []any{}}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_NATIVE_RETURN_REQUEST"); p != "" {
		raw, er := os.ReadFile(p)
		if er != nil {
			t.Fatal(er)
		}
		if er = json.Unmarshal(raw, &returnRequest); er != nil {
			t.Fatal(er)
		}
	}
	call(a2, "move", returnRequest, true)
	now = now.Add(2 * time.Minute)
	call(b, "ping", entry, true)
	current, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, gameplay.Key(44147, 1)) != route[len(route)-1] || gameplay.Get(current, gameplay.Key(19147, 1)) <= 9 || gameplay.Get(current, gameplay.Key(37147, 1)) != 0 {
		t.Fatal("actual WS automatic return/refill/departure failed")
	}
	records := data(call(a2, "getSpeedUpRecord", args, true))
	returned := data(call(a2, "backAutoSpeedUp", args, true))
	call(a2, "backAutoSpeedUp", args, false)
	current, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, 33147) != 0 || gameplay.Get(current, gameplay.Key(13005, 101000)) != 997 {
		t.Fatal("speed escrow final refund mismatch")
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_SPEED_WIRE"); p != "" {
		snapshot, er := current.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"attributes": snapshot, "route": route, "home": home, "moving": moving, "records": records, "refund": returned})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	_ = data
	_ = roles
}
