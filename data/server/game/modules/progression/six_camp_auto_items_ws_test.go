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

func TestSixCampAutoItemsWebSockets(t *testing.T) {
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
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampHome(reg, world)
	m.registerSixCampAutoSummon(reg, world)
	m.registerSixCampAutoItems(reg, world)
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
	now = now.Add(time.Minute)
	call(a, "receiveReputationReward", args, true)
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		defer c.Close()
		windows = append(windows, c)
		write(c, map[string]any{"": int64(1000 + i), "mod": "sixCamp", "op": "autoUseItem", "data": map[string]any{"activityId": 812, "count": 1, "autoUseItem": true}})
	}
	wins := 0
	for i, c := range windows {
		if response(c, int64(1000+i))["code"] == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal("actual WS duplicate reserve item", wins)
	}

	call(a, "autoUseItem", map[string]any{"activityId": 812, "count": 1, "autoUseItem": true}, false)
	call(a, "autoUseItem", map[string]any{"activityId": 812, "count": 1.5, "autoUseItem": true}, false)
	call(a, "autoUseItem", map[string]any{"activityId": 812, "count": 0, "autoUseItem": 1}, false)
	current, err := store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, 14147) != 1 || gameplay.Get(current, gameplay.Key(13005, 110193)) != 0 {
		t.Fatal("actual WS escrow missing")
	}
	call(a, "setAutoSummon", map[string]any{"activityId": 812, "soldierType": 1, "auto": true}, true)
	result := data(call(a, "getUseItemRecord", args, true))
	call(a, "backAutoUseItem", args, false)
	current, err = store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(current, 14147) != 0 || gameplay.Get(current, gameplay.Key(19147, 1)) != 2 {
		t.Fatal("natural reserve and escrow did not recruit")
	}
	// A second real one-minute camp production gives a refundable escrow item.
	now = now.Add(time.Minute)
	call(a, "receiveReputationReward", args, true)
	call(a, "autoUseItem", map[string]any{"activityId": 812, "count": 1, "autoUseItem": false}, true)
	returned := data(call(a, "backAutoUseItem", args, true))
	call(a, "backAutoUseItem", args, false)
	a.Close()
	a2 := connect(account)
	defer a2.Close()
	call(a2, "enter", entry, true)
	call(a2, "autoUseItem", map[string]any{"activityId": 812, "count": 0, "autoUseItem": false}, true)
	if p := os.Getenv("SHIGUANG_SIX_CAMP_ITEMS_WIRE"); p != "" {
		current, er := store.LoadOrCreate(account, makers[account])
		if er != nil {
			t.Fatal(er)
		}
		attrs, er := current.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"attributes": attrs, "records": result, "refund": returned})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
