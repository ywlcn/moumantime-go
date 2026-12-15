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

func TestUnionAreaWarRoundWebSockets(t *testing.T) {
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
	accounts := []string{fmt.Sprintf("territory-round-ws-%d-a", stamp), fmt.Sprintf("territory-round-ws-%d-b", stamp), fmt.Sprintf("territory-round-ws-%d-foreign", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1, accounts[2]: stamp/1000 + 2}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(5001, 1)
		r.Set(1061, 17)
		if acc == accounts[2] {
			r.Set(1061, 29)
		}
		r.Set(gameplay.Key(2004, 1022), 1)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		r.Set(gameplay.Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(gameplay.Key(13005, 101000), 10000)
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
	m.registerUnionAreaWarCities(reg, world)
	m.registerUnionAreaWarBuild(reg, world)
	m.registerActivities(reg)
	m.registerUnionAreaWarBootstrap(reg, world)
	m.registerActivityRankList(reg, world)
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

	params := func(id, n, c int64) map[string]any {
		return map[string]any{"activityId": 820, "params": []any{map[string]any{"id": id, "count": n, "propCount": c, "age": 101}}}
	}
	red := call(peak, "unionareawar", "redpoint", map[string]any{"activityId": 820}, true)
	base := call(peak, "unionareawar", "baseInfo", map[string]any{"activityId": 820}, true)
	activityDetail := call(peak, "activity", "detail", map[string]any{"activityId": 820}, true)
	call(peak, "activity", "detail", map[string]any{"activityId": 821}, false)
	call(peak, "probe", "all", map[string]any{}, true)
	initial := call(peak, "unionareawar", "stronghold_detail", map[string]any{"activityId": 820, "unionId": 71}, true)
	built := call(peak, "unionareawar", "stronghold_build", params(1, 1, 10), true)
	for _, q := range []map[string]any{params(1, 1, 10), params(1, 2, 1), params(9, 1, 10), params(3, 4, 15), params(2, 2, 100)} {
		call(peak, "unionareawar", "stronghold_build", q, false)
		call(peak, "probe", "all", map[string]any{}, true)
	}
	multi := params(3, 1, 5)
	multi["params"] = []any{map[string]any{"id": 3, "count": 1, "propCount": 5, "age": 101}, map[string]any{"id": 3, "count": 2, "propCount": 10, "age": 101}, map[string]any{"id": 3, "count": 3, "propCount": 15, "age": 101}}
	donated := call(peak, "unionareawar", "stronghold_build", multi, true)
	call(peer, "unionareawar", "stronghold_build", params(3, 1, 5), true)
	call(peer, "unionareawar", "stronghold_build", params(3, 2, 10), true)
	advanced := call(peak, "unionareawar", "stronghold_build", params(2, 1, 50), true)
	rank := call(peak, "rank", "list", map[string]any{"activityId": 820, "rankType": 5, "bigRankType": nil}, true)
	foreignRank := call(foreign, "rank", "list", map[string]any{"activityId": 820, "rankType": 5}, true)
	call(peak, "rank", "list", map[string]any{"activityId": 820, "rankType": 4}, false)
	call(peak, "probe", "all", map[string]any{}, true)
	detail := call(peak, "unionareawar", "stronghold_detail", map[string]any{"activityId": 820, "unionId": 71}, true)
	again := connect(accounts[0])
	defer again.Close()
	relogin := call(again, "unionareawar", "stronghold_detail", map[string]any{"activityId": 820, "unionId": 71}, true)
	r, er := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if er != nil || gameplay.Get(r, gameplay.Key(13005, 101000)) != 9913 {
		t.Fatalf("persisted debit %v %d", er, gameplay.Get(r, gameplay.Key(13005, 101000)))
	}
	act := activityDetail["data"].(map[string]any)["activity"].(map[string]any)
	main := act["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mainConfig"].(map[string]any)
	start, _ := message.Integer(main["beginTime"])
	clockMS.Store(start + 104*3600*1000 + 1000)
	finalPrepare := call(peak, "unionareawar", "stronghold_detail", map[string]any{"activityId": 820, "unionId": 71}, true)
	if finalPrepare["data"].(map[string]any)["up"] != true {
		t.Fatal("finalist state missing")
	}
	clockMS.Store(start + 129*3600*1000 + 1000)
	finalFight := call(peak, "unionareawar", "stronghold_detail", map[string]any{"activityId": 820, "unionId": 71}, true)
	call(peak, "unionareawar", "stronghold_build", params(2, 1, 50), false)
	call(peak, "probe", "all", map[string]any{}, true)
	finalRed := call(peak, "unionareawar", "redpoint", map[string]any{"activityId": 820}, true)
	if file := os.Getenv("UNION_AREA_WAR_ROUND_WS_FIXTURE"); file != "" {
		data, er := json.Marshal(map[string]any{"finalPrepare": finalPrepare, "finalFight": finalFight, "finalRed": finalRed, "activityDetail": activityDetail, "red": red, "base": base, "actorId": ids[accounts[0]], "peerId": ids[accounts[1]], "initial": initial, "built": built, "donated": donated, "advanced": advanced, "rank": rank, "foreignRank": foreignRank, "detail": detail, "relogin": relogin, "configs": gameplay.UnionAreaWarDonateConfigs()})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, data, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
