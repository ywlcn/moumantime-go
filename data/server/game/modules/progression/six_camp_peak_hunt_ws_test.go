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

func TestSixCampPeakHuntAchievementWebSockets(t *testing.T) {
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
		delete(u.Guilds[71].Members, ids[accounts[1]])
		u.Guilds[72] = &gameplay.UnionData{ID: 72, Name: "Enemy", Leader: ids[accounts[1]], Members: map[int64]gameplay.UnionMember{ids[accounts[1]]: {ID: ids[accounts[1]], Account: accounts[1]}}}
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
	m.registerSixCampHunt(reg, world)
	m.registerActivities(reg)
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

	args := map[string]any{"activityId": 815, "floorId": 10000, "groupId": 1}
	call(peak, "sixCamp", "enter", args, true)
	call(peer, "sixCamp", "enter", args, true)
	call(peak, "sixCamp", "syncPower", map[string]any{"activityId": 815}, true)
	call(peer, "sixCamp", "syncPower", map[string]any{"activityId": 815}, true)
	var target, origin int64
	for _, tile := range cfg.Tables["SixCampTile"] {
		if tile.N("mapType") != 2 || tile.N("city") == 0 {
			continue
		}
		canonical := tile.N("tid")
		for _, row := range cfg.Tables["SixCampTile"] {
			if row.N("mapType") == 2 && row.N("city") == tile.N("city") && row.N("tid") < canonical {
				canonical = row.N("tid")
			}
		}
		if canonical != tile.N("tid") {
			continue
		}
		for _, row := range cfg.Tables["SixCampTile"] {
			if row.N("mapType") == 2 && row.N("tid") != canonical {
				origin = row.N("tid")
				break
			}
		}
		target = canonical
		break
	}
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var v gameplay.SixCampPeakMapState
		if er := json.Unmarshal(rs[world].Data["six-camp-peak:map"], &v); er != nil {
			return er
		}
		v.Tiles[target] = &gameplay.SixCampTileState{Tile: target, Camp: 102, WallHP: 100, NPCs: []gameplay.SixCampNPCUnit{}}
		for i, a := range accounts {
			var army gameplay.SixCampPeakMilitary
			if er := json.Unmarshal(rs[a].Data["six-camp-peak:military"], &army); er != nil {
				return er
			}
			count, home := int64(200), origin
			if i == 1 {
				count, home = 10, target
			}
			army.Troops[1] = &gameplay.SixCampPeakTroop{Tid: 101, Count: count, Max: 300, Home: home, Moving: i == 0}
			army.Reserve = 1
			raw, er := json.Marshal(army)
			if er != nil {
				return er
			}
			rs[a].Data["six-camp-peak:military"] = raw
		}
		key := fmt.Sprintf("%d:1", ids[accounts[0]])
		v.Marches[key] = &gameplay.SixCampMarch{Account: accounts[0], UnionID: 71, Period: v.Period, Group: 1, Info: gameplay.SixCampPathInfo{PlayerID: ids[accounts[0]], SoldierType: 1, CurTile: origin, StartMs: now.UnixMilli() - 2000, ArriveMs: now.UnixMilli() - 1000, PathList: []int64{origin, target}}}
		raw, er := json.Marshal(v)
		if er != nil {
			return er
		}
		rs[world].Data["six-camp-peak:map"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before := call(peak, "sixCamp", "getTileDetail", map[string]any{"activityId": 815, "tileTid": target}, true)
	r, _ := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	var army gameplay.SixCampPeakMilitary
	json.Unmarshal(r.Data["six-camp-peak:military"], &army)
	if army.Merit != 110 {
		t.Fatal("actual battle merit", army.Merit, before)
	}
	detail := call(peak, "activity", "detail", map[string]any{"activityId": 815}, true)
	hunt := call(peak, "sixCamp", "huntScore", map[string]any{"activityId": 815, "count": 1}, true)
	if gameconfig.Number(hunt["data"].(map[string]any)["gainScore"]) != 10 {
		t.Fatal("hunt gain", hunt)
	}
	call(peak, "sixCamp", "huntScore", map[string]any{"activityId": 815, "count": 1}, false)
	call(peer, "sixCamp", "huntScore", map[string]any{"activityId": 815, "count": 1}, false)
	claim := call(peak, "activity", "getConditionRewards", map[string]any{"activityId": 815, "idList": []any{12801, 12802}}, true)
	call(peak, "activity", "getConditionRewards", map[string]any{"activityId": 815, "idList": []any{12801}}, false)
	after := call(peak, "activity", "detail", map[string]any{"activityId": 815}, true)
	call(peak, "user", "login", map[string]any{"token": accounts[0]}, true)
	again := call(peak, "sixCamp", "enter", args, true)
	r, _ = store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if gameplay.Get(r, gameplay.Key(13005, 101000)) != 5 || gameplay.Get(r, gameplay.Key(13005, 139002)) != 120 || gameplay.Get(r, gameplay.Key(19147, 1)) != 777 {
		t.Fatal("relogin assets/812", r.Attributes)
	}
	_ = dtValue
	if file := os.Getenv("SIX_PEAK_HUNT_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"detail": detail, "hunt": hunt, "claim": claim, "after": after, "again": again})
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
