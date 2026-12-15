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

func TestUnionAreaWarFoundationWebSockets(t *testing.T) {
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
	accounts := []string{fmt.Sprintf("territory-ws-%d-a", stamp), fmt.Sprintf("territory-ws-%d-b", stamp), fmt.Sprintf("territory-ws-%d-foreign", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1, accounts[2]: stamp/1000 + 2}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(1061, 17)
		if acc == accounts[2] {
			r.Set(1061, 29)
		}
		r.Set(gameplay.Key(2004, 1022), 1)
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
			if a == accounts[2] {
				continue
			}
			u.Guilds[71].Members[ids[a]] = gameplay.UnionMember{ID: ids[a], Account: a}
		}
		u.Guilds[72] = &gameplay.UnionData{ID: 72, Name: "Other realm", Leader: ids[accounts[2]], Members: map[int64]gameplay.UnionMember{ids[accounts[2]]: {ID: ids[accounts[2]], Account: accounts[2]}}}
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
	m.registerUnionAreaWarFoundation(reg, world)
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
	foreign := connect(accounts[2])
	defer foreign.Close()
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

	args := map[string]any{"activityId": 820}
	base := call(peak, "unionareawar", "baseInfo", args, true)
	if gameconfig.Number(base["data"].(map[string]any)["selfRank"]) != 1 {
		t.Fatal("actual guild missing", base)
	}
	groups := call(peak, "unionareawar", "groupDanInfo", args, true)
	group := call(peak, "unionareawar", "group_info", map[string]any{"activityId": 820, "groupId": 1, "danId": 1}, true)
	foreignBase := call(foreign, "unionareawar", "baseInfo", args, true)
	foreignGroup := call(foreign, "unionareawar", "group_info", map[string]any{"activityId": 820, "groupId": 1, "danId": 1}, true)
	for i, out := range []map[string]any{group, foreignGroup} {
		rows := out["data"].(map[string]any)["groupInfo"].([]any)
		if len(rows) != 1 {
			t.Fatal("realm group leak", out)
		}
		row := rows[0].(map[string]any)
		expectedServer := int64(17)
		if i == 1 {
			expectedServer = 29
		}
		if gameconfig.Number(row["serverId"]) != expectedServer || gameconfig.Number(row["unionId"]) != int64(71+i) {
			t.Fatal("wrong realm owner", out)
		}
	}
	if gameconfig.Number(foreignBase["data"].(map[string]any)["selfRank"]) != 1 {
		t.Fatal("foreign rank leaked")
	}
	call(peak, "unionareawar", "group_info", map[string]any{"activityId": 820, "groupId": 99, "danId": 1}, false)
	call(peak, "unionareawar", "baseInfo", map[string]any{"activityId": 815}, false)
	call(peak, "unionareawar", "baseInfo", map[string]any{"activityId": "820"}, false)
	peerBase := call(peer, "unionareawar", "baseInfo", args, true)
	call(peak, "user", "login", map[string]any{"token": accounts[0]}, true)
	again := call(peak, "unionareawar", "baseInfo", args, true)
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var u gameplay.UnionRegistry
		if er := json.Unmarshal(rs[world].Data["unions"], &u); er != nil {
			return er
		}
		delete(u.Guilds[71].Members, ids[accounts[1]])
		u.Guilds[73] = &gameplay.UnionData{ID: 73, Name: "Late guild", Leader: ids[accounts[1]], Members: map[int64]gameplay.UnionMember{ids[accounts[1]]: {ID: ids[accounts[1]], Account: accounts[1]}}}
		raw, er := json.Marshal(u)
		rs[world].Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	late := call(peer, "unionareawar", "baseInfo", args, true)
	if gameconfig.Number(late["data"].(map[string]any)["selfRank"]) != 0 {
		t.Fatal("late guild qualified")
	}
	_ = dtValue
	// Force an inconsistent collected participant on a new period. Exhausted retries
	// must produce a normal refusal; repairing it on the same socket must recover.
	clockMS.Store(now.Add(7 * 24 * time.Hour).UnixMilli())
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var u gameplay.UnionRegistry
		if er := json.Unmarshal(rs[world].Data["unions"], &u); er != nil {
			return er
		}
		u.Guilds[71].Members[ids[accounts[0]]] = gameplay.UnionMember{ID: ids[accounts[0]], Account: accounts[1]}
		raw, er := json.Marshal(u)
		rs[world].Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	retryRefusal := call(peak, "unionareawar", "baseInfo", args, false)
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var u gameplay.UnionRegistry
		if er := json.Unmarshal(rs[world].Data["unions"], &u); er != nil {
			return er
		}
		u.Guilds[71].Members[ids[accounts[0]]] = gameplay.UnionMember{ID: ids[accounts[0]], Account: accounts[0]}
		raw, er := json.Marshal(u)
		rs[world].Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	recovered := call(peak, "unionareawar", "baseInfo", args, true)
	if file := os.Getenv("UNION_AREA_WAR_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"base": base, "groups": groups, "group": group, "peer": peerBase, "again": again, "late": late, "foreignBase": foreignBase, "foreignGroup": foreignGroup, "retryRefusal": retryRefusal, "recovered": recovered})
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
