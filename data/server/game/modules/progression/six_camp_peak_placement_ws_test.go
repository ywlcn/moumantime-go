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
	"shiguang/game/modules/role"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampPeakPlacementDualViewWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("peak-display-ws-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-display-ws-%d-a", stamp), fmt.Sprintf("peak-display-ws-%d-b", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(gameplay.Key(2004, 1034), 1)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		r.Set(gameplay.Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(gameplay.Key(13005, 101000), 2)
		r.Set(gameplay.Key(13005, 110193), 20)
		return r
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for _, a := range accounts {
		makers[a] = func() *storage.Role { return init(a) }
	}
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Name: "Peak WS", Leader: ids[accounts[0]], Members: map[int64]gameplay.UnionMember{}}}}
		for _, a := range accounts {
			u.Guilds[71].Members[ids[a]] = gameplay.UnionMember{ID: ids[a], Account: a}
		}
		raw, e := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	var clockMS atomic.Int64
	clockMS.Store(now.UnixMilli())
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.UnixMilli(clockMS.Load()) }}, Initialize: init}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	(&role.Module{Context: ctx}).RegisterHandlers(reg)
	reg.ProjectFrame = ctx.ProjectSixCampFrame
	reg.PollChanges = ctx.PollChanges
	reg.DrainPushes = ctx.Drain
	reg.BroadcastResult = ctx.BroadcastResult
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		o, _ := message.Object(q.Data)
		a, _ := o["token"].(string)
		if ids[a] == 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "bad login")}, nil
		}
		r, e := store.LoadOrCreate(a, makers[a])
		if e != nil {
			return message.Result{}, e
		}
		s.Account = a
		s.RoleID = r.ID
		s.Authenticated = true
		s.PushAfter = ctx.NotificationCursor()
		dt, e := r.Snapshot()
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"dt": dt}}}, e
	})
	reg.Register("probe", "all", func(s *message.Session, q proto.Request) (message.Result, error) {
		r, e := store.LoadOrCreate(s.Account, makers[s.Account])
		if e != nil {
			return message.Result{}, e
		}
		dt, e := r.Snapshot()
		p := proto.Push{OpCode: 10230001, Data: map[string]any{"source": "normal"}}
		return message.Result{BeforeResponse: []proto.Push{p}, Response: proto.Response{Sequence: q.Sequence, Changed: dt}, Pushes: []proto.Push{p, {OpCode: 123456, Data: "marker"}}}, e
	})
	var handlers sync.WaitGroup
	gw := &gateway.Gateway{Registry: reg}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer func() { srv.Close(); handlers.Wait() }()
	decode := func(raw []byte) map[string]any {
		d := msgpack.NewDecoder(bytes.NewReader(raw))
		d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
			n, e := d.DecodeMapLen()
			if e != nil {
				return nil, e
			}
			m := map[string]any{}
			for i := 0; i < n; i++ {
				k, e := d.DecodeInterface()
				if e != nil {
					return nil, e
				}
				v, e := d.DecodeInterface()
				if e != nil {
					return nil, e
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		})
		out := map[string]any{}
		if e := d.Decode(&out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	read := func(c *websocket.Conn) map[string]any {
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, b, e := c.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		return decode(b)
	}
	seq := int64(0)
	call := func(c *websocket.Conn, mod, op string, data any, want bool) map[string]any {
		seq++
		b, _ := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if e := c.WriteMessage(websocket.BinaryMessage, b); e != nil {
			t.Fatal(e)
		}
		for {
			out := read(c)
			n, _ := message.Integer(out[""])
			if n != seq {
				continue
			}
			if (out["code"] == nil) != want {
				t.Fatalf("%s: %v", op, out)
			}
			return out
		}
	}
	connect := func(a string) *websocket.Conn {
		c, _, e := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1), http.Header{"Origin": []string{srv.URL}})
		if e != nil {
			t.Fatal(e)
		}
		call(c, "user", "login", map[string]any{"token": a}, true)
		return c
	}
	normal, peak, peer := connect(accounts[0]), connect(accounts[0]), connect(accounts[1])
	defer normal.Close()
	defer peak.Close()
	defer peer.Close()
	dtValue := func(out map[string]any, key string) int64 {
		dt, _ := out["changed"].([]any)
		for i := 0; i < len(dt); i += 2 {
			if fmt.Sprint(dt[i]) == key {
				n, _ := message.Integer(dt[i+1])
				return n
			}
		}
		return -999
	}
	periodMS := gameconfig.Number(ctx.Engine.SixCampPeakMain().(map[string]any)["beginTime"])
	key := fmt.Sprint(gameplay.Key(51147, periodMS+1))
	value := func(out map[string]any) bool {
		dt, _ := out["changed"].([]any)
		for i := 0; i < len(dt); i += 2 {
			if fmt.Sprint(dt[i]) == key {
				v, ok := dt[i+1].(bool)
				if !ok {
					t.Fatal("intro not boolean", dt[i+1])
				}
				return v
			}
		}
		t.Fatal("intro key absent", key, out)
		return false
	}
	call(peak, "role", "updateDt", []any{key, true}, false)
	first := call(peak, "sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
	if messageNum := gameconfig.Number(first["data"].(map[string]any)["camp"]); messageNum != 101 {
		t.Fatal("camp missing", first)
	}
	call(peak, "role", "updateDt", []any{fmt.Sprint(gameplay.Key(51147, periodMS+2)), true}, false)
	if value(first) || dtValue(first, "119147") != 777 {
		t.Fatal("home page incorrectly grants military entry", first)
	}
	ack := call(peak, "role", "updateDt", []any{key, true}, true)
	if !value(ack) {
		t.Fatal("ack missing")
	}
	stale := call(peak, "role", "updateDt", []any{key, false}, true)
	if !value(stale) {
		t.Fatal("stale reset")
	}
	call(normal, "role", "updateDt", []any{key, true}, false)
	call(peak, "role", "updateDt", []any{key, 2}, false)
	call(peak, "role", "updateDt", []any{fmt.Sprint(gameplay.Key(51147, periodMS-7*86400000+1)), true}, false)
	other := call(peer, "sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
	if value(other) {
		t.Fatal("cross account intro leak")
	}
	call(peak, "sixCamp", "playerBaseData", map[string]any{"activityId": 999}, false)
	call(peak, "user", "login", map[string]any{"token": "bad"}, false)
	call(peak, "role", "updateDt", []any{key, true}, true)
	stored, _ := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if len(stored.Data["six-camp-peak:military"]) != 0 || gameplay.Get(stored, gameplay.Key(51147, periodMS+1)) != 0 {
		t.Fatal("intro altered military or ordinary attrs")
	}
	call(peak, "user", "login", map[string]any{"token": accounts[0]}, true)
	call(peak, "role", "updateDt", []any{key, true}, false)
	again := call(peak, "sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
	if !value(again) {
		t.Fatal("intro lost after relogin")
	}
	call(peak, "sixCamp", "playerBaseData", map[string]any{"activityId": 812}, true)
	call(peak, "role", "updateDt", []any{key, true}, false)
	if file := os.Getenv("SIX_PEAK_PLACEMENT_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"first": first, "ack": ack, "stale": stale, "again": again, "key": key})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
