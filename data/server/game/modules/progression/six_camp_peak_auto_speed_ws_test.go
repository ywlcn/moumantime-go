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

func TestSixCampPeakAutoSpeedWebSockets(t *testing.T) {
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
	world := fmt.Sprintf("peak-battle-ws-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-battle-ws-%d-a", stamp), fmt.Sprintf("peak-battle-ws-%d-b", stamp)}
	ids := map[string]int64{accounts[0]: 5001, accounts[1]: 5002}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(gameplay.Key(2004, 1034), 1)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		r.Set(gameplay.Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(gameplay.Key(13005, 101000), 30)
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
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	var clockMS atomic.Int64
	clockMS.Store(now.UnixMilli())
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.UnixMilli(clockMS.Load()) }}, Initialize: init}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampRecord(reg, world)
	m.registerSixCampPeakBootstrap(reg, world)
	m.registerSixCampAutoSpeed(reg, world)
	m.registerSixCampAutoSummon(reg, world)
	for _, op := range []string{"rankState", "getCommonRankReward", "getRankReward"} {
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.sixCampPeakKingReward(s, q, world, op)
		})
	}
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
	observed := []map[string]any{}
	read := func(c *websocket.Conn) map[string]any {
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, b, e := c.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		out := decode(b)
		if code, _ := message.Integer(out["opCode"]); code == 10230001 || code == 10230003 {
			if code == 10230003 {
				if data, ok := out["data"].(map[string]any); !ok || data["defenderInfoList"] == nil {
					t.Fatal("unrefreshed defender notice", out)
				}
			}
			observed = append(observed, out)
		}
		return out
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
	args := map[string]any{"activityId": 815, "floorId": 10000, "groupId": 1}
	enter := call(peak, "sixCamp", "enter", args, true)
	if dtValue(enter, "119147") != 0 || dtValue(enter, "26147") != 101 {
		t.Fatal("peak enter leaked normal", enter)
	}
	call(peer, "sixCamp", "enter", args, true)

	deposit := call(peak, "sixCamp", "autoSpeedUp", map[string]any{"activityId": 815, "count": 3, "autoSpeedUp": false, "maxMoveTime": 10}, true)
	if dtValue(deposit, "33147") != 3 {
		t.Fatal("deposit projection")
	}
	call(peak, "sixCamp", "autoSpeedUp", map[string]any{"activityId": 815, "count": 40, "autoSpeedUp": true, "maxMoveTime": 10}, false)
	call(peak, "sixCamp", "autoSpeedUp", map[string]any{"activityId": 815, "count": 0, "autoSpeedUp": true, "maxMoveTime": 11}, false)
	refund := call(peak, "sixCamp", "backAutoSpeedUp", map[string]any{"activityId": 815}, true)
	call(peak, "sixCamp", "backAutoSpeedUp", map[string]any{"activityId": 815}, false)
	clockMS.Add(600000)
	call(peak, "sixCamp", "syncPower", map[string]any{"activityId": 815}, true)
	call(peak, "sixCamp", "useCavalryItem", map[string]any{"activityId": 815, "useCount": 1}, true)
	summon := call(peak, "sixCamp", "setAutoSummon", map[string]any{"activityId": 815, "soldierType": 1, "auto": true}, true)
	home := dtValue(summon, "144147")
	var target int64
	h := cfg.Get("SixCampTile", home)
	for _, r := range cfg.Tables["SixCampTile"] {
		dx, dy := r.N("x")-h.N("x"), r.N("y")-h.N("y")
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if r.N("mapType") == 2 && r.N("city") == 0 && dx+dy == 1 {
			target = r.N("tid")
			break
		}
	}
	if target == 0 {
		t.Fatal("no neighbor", home)
	}
	call(peak, "sixCamp", "move", map[string]any{"activityId": 815, "soldierType": 1, "pathList": []int64{home, target}, "homePathList": []int64{home, target}}, true)
	consumed := call(peak, "sixCamp", "autoSpeedUp", map[string]any{"activityId": 815, "count": 10, "autoSpeedUp": true, "maxMoveTime": 10}, true)
	if dtValue(consumed, "33147") >= 10 {
		t.Fatal("did not speed up", consumed)
	}
	records := call(peak, "sixCamp", "getSpeedUpRecord", map[string]any{"activityId": 815}, true)
	ack := call(peak, "role", "updateDt", []any{11147, 1}, true)
	if dtValue(ack, "11147") != 1 {
		t.Fatal("choice ack")
	}
	again := connect(accounts[0])
	defer again.Close()
	call(again, "sixCamp", "enter", args, true)
	call(again, "sixCamp", "getSpeedUpRecord", map[string]any{"activityId": 815}, true)
	if target := os.Getenv("SIX_PEAK_AUTO_SPEED_WS_FIXTURE"); target != "" {
		raw, _ := json.Marshal(map[string]any{"deposit": deposit, "refund": refund, "consumed": consumed, "records": records})
		if er := os.WriteFile(target, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
