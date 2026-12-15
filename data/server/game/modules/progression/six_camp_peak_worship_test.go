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

func TestSixCampPeakWorshipWebSockets(t *testing.T) {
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
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampRecord(reg, world)
	m.registerSixCampPeakBootstrap(reg, world)
	m.registerSixCampWorship(reg, world)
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
				if b, ok := dt[i+1].(bool); ok {
					if b {
						return 1
					}
					return 0
				}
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
	call(peer, "sixCamp", "syncPower", map[string]any{"activityId": 815}, true)
	call(peak, "sixCamp", "syncPower", map[string]any{"activityId": 815}, true)
	item := call(peak, "sixCamp", "useCavalryItem", map[string]any{"activityId": 815, "useCount": 10}, true)
	if dtValue(item, "21147") != 10 {
		t.Fatal("item reserve", item)
	}
	summon := call(peak, "sixCamp", "summon", map[string]any{"activityId": 815, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}}, true)
	if dtValue(summon, "119147") != 10 || dtValue(summon, "21147") != 0 {
		t.Fatal("peak soldier mutation", summon)
	}
	call(peak, "sixCamp", "march", map[string]any{"activityId": 815}, false)
	call(peak, "sixCamp", "summon", map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 1}}}, false)
	call(peak, "role", "updateDt", []any{int64(63147), int64(1)}, false)
	// Rejected entry and failed login must not switch this connection's view.
	call(peak, "sixCamp", "enter", map[string]any{"activityId": 812, "floorId": 1, "groupId": 1}, false)
	call(peak, "user", "login", map[string]any{"token": "bad"}, false)
	ping := call(peak, "sixCamp", "ping", args, true)
	if dtValue(ping, "119147") != 10 {
		t.Fatal("failed request switched view")
	}
	heartbeat := func(c *websocket.Conn) map[string]any {
		if e := c.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); e != nil {
			t.Fatal(e)
		}
		for {
			out := read(c)
			if out["t"] != nil {
				return out
			}
		}
	}
	ctx.MarkChanged(accounts[0])
	ctx.MarkChanged(accounts[1])
	if dtValue(heartbeat(normal), "119147") != 777 || dtValue(heartbeat(peak), "119147") != 10 || dtValue(heartbeat(peer), "119147") != 0 {
		t.Fatal("heartbeat crossed account/view")
	}
	// BeforeResponse, direct pushes, and peer broadcasts all use the same outlet.
	before := call(peak, "probe", "all", nil, true)
	if dtValue(before, "119147") != 10 {
		t.Fatal("direct response projection")
	}
	marker := read(peak)
	if n, _ := message.Integer(marker["opCode"]); n != 123456 {
		t.Fatal("normal direct push reached peak", marker)
	}
	heartbeat(normal)
	queued := read(normal)
	if n, _ := message.Integer(queued["opCode"]); n != 10230001 {
		t.Fatal("normal peer broadcast missing", queued)
	}
	read(normal)
	// Queue a normal map push directly, then prove peak skips it but keeps marker.
	ctx.Enqueue(accounts[0], proto.Push{OpCode: 10230002, Data: map[string]any{"normal": true}})
	ctx.Enqueue(accounts[0], proto.Push{OpCode: 123457, Data: "queued marker"})
	heartbeat(peak)
	queued = read(peak)
	if n, _ := message.Integer(queued["opCode"]); n != 123457 {
		t.Fatal("queued normal push reached peak", queued)
	}
	// All persistent normal military keys survive peak operations byte-for-byte.
	var workers sync.WaitGroup
	for i := 0; i < 12; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			c, _, er := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1), http.Header{"Origin": []string{srv.URL}})
			if er != nil {
				t.Error(er)
				return
			}
			defer c.Close()
			steps := []proto.Request{{Sequence: 1, Module: "user", Operation: "login", Data: map[string]any{"token": accounts[i%2]}}, {Sequence: 2, Module: "sixCamp", Operation: "enter", Data: args}, {Sequence: 3, Module: "sixCamp", Operation: "useCavalryItem", Data: map[string]any{"activityId": 815, "useCount": 1}}}
			for _, q := range steps {
				b, _ := msgpack.Marshal(map[string]any{"": q.Sequence, "mod": q.Module, "op": q.Operation, "data": q.Data})
				if er = c.WriteMessage(websocket.BinaryMessage, b); er != nil {
					t.Error(er)
					return
				}
				out := read(c)
				if out["code"] != nil {
					t.Error("concurrent peak item refused", out)
					return
				}
			}
		}(i)
	}
	workers.Wait()
	persisted, e := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if e != nil || gameplay.Get(persisted, gameplay.Key(19147, 1)) != 777 || gameplay.Get(persisted, 21147) != 888 || len(persisted.Data["six-camp:military"]) != 0 {
		t.Fatal("peak changed normal military", e)
	}
	var home int64
	for i := 0; i < len(summon["changed"].([]any)); i += 2 {
		dt := summon["changed"].([]any)
		if fmt.Sprint(dt[i]) == "144147" {
			home, _ = message.Integer(dt[i+1])
		}
	}
	var target int64
	from := cfg.Get("SixCampTile", home)
	for _, tile := range cfg.Tables["SixCampTile"] {
		dx, dy := tile.N("x")-from.N("x"), tile.N("y")-from.N("y")
		near := (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (from.N("y")%2 == 0 && dx == -1) || (from.N("y")%2 != 0 && dx == 1)))
		if tile.N("mapType") == 2 && tile.N("city") == from.N("city") && near {
			target = tile.N("tid")
			break
		}
	}
	if target == 0 {
		t.Fatal("no neighbour")
	}
	moved := call(peak, "sixCamp", "move", map[string]any{"activityId": 815, "soldierType": 1, "pathList": []any{home, target}, "homePathList": []any{}}, true)
	if dtValue(moved, "137147") != 1 {
		t.Fatal("moving flag absent", moved)
	}
	ctx.Enqueue(accounts[0], proto.Push{OpCode: 123459, Data: "movement fence"})
	ctx.Enqueue(accounts[1], proto.Push{OpCode: 123459, Data: "movement fence"})
	drainToFence := func(c *websocket.Conn, want bool) map[string]any {
		heartbeat(c)
		found := false
		var notice map[string]any
		for {
			p := read(c)
			op, _ := message.Integer(p["opCode"])
			if _, leak := p["SixCampActivityID"]; leak {
				t.Fatal("internal tag serialized")
			}
			if op == 10230002 {
				if data, ok := p["data"].(map[string]any); ok && data["changeSoldierList"] != nil {
					found = true
					notice = p
				}
			}
			if op == 123459 {
				break
			}
		}
		if found != want {
			t.Fatal("movement push view mismatch", found, want)
		}
		return notice
	}
	drainToFence(normal, false)
	pathNotice := drainToFence(peer, true)
	speed := call(peak, "sixCamp", "speedUp", map[string]any{"activityId": 815, "soldierType": 1}, true)
	clockMS.Add(60000)
	detail := call(peer, "sixCamp", "getTileDetail", map[string]any{"activityId": 815, "tileTid": home}, true)
	if len(detail["data"].(map[string]any)["defenderList"].([]any)) != 1 {
		t.Fatal("peer failed to advance actual arrival", detail)
	}
	arrived := call(peak, "sixCamp", "ping", args, true)
	if dtValue(arrived, "137147") != 0 || dtValue(arrived, "144147") != target {
		t.Fatal("arrival missing", arrived)
	}
	// Find an actual walkable home-city route ending at its first adjacent enemy tile.
	near := func(a, b gameconfig.Row) bool {
		dx, dy := b.N("x")-a.N("x"), b.N("y")-a.N("y")
		return (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (a.N("y")%2 == 0 && dx == -1) || (a.N("y")%2 != 0 && dx == 1)))
	}
	city := cfg.Get("SixCampTile", home).N("city")
	findPath := func(start, goal int64) []any {
		queue := [][]int64{{start}}
		seen := map[int64]bool{start: true}
		for len(queue) > 0 {
			path := queue[0]
			queue = queue[1:]
			last := path[len(path)-1]
			if (goal != 0 && last == goal) || (goal == 0 && cfg.Get("SixCampTile", last).N("city") != city) {
				out := []any{}
				for _, id := range path {
					out = append(out, id)
				}
				return out
			}
			if last != start && cfg.Get("SixCampTile", last).N("city") != city {
				continue
			}
			for _, r := range cfg.Tables["SixCampTile"] {
				id := r.N("tid")
				if r.N("mapType") == 2 && !seen[id] && near(cfg.Get("SixCampTile", last), r) {
					seen[id] = true
					next := append(append([]int64{}, path...), id)
					queue = append(queue, next)
				}
			}
		}
		return nil
	}
	path := findPath(target, 0)
	if len(path) < 2 {
		t.Fatal("no enemy neighbour route")
	}
	enemy, _ := message.Integer(path[len(path)-1])
	back := findPath(home, enemy)
	if len(back) < 2 {
		t.Fatal("no home route")
	}
	// Seed a real defending troop into the persisted independent map fixture.
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var v gameplay.SixCampPeakMapState
		if er := json.Unmarshal(rs[world].Data["six-camp-peak:map"], &v); er != nil {
			return er
		}
		canonical := enemy
		for _, r := range cfg.Tables["SixCampTile"] {
			if cfg.Get("SixCampTile", enemy).N("city") != 0 && r.N("mapType") == 2 && r.N("city") == cfg.Get("SixCampTile", enemy).N("city") && r.N("tid") < canonical {
				canonical = r.N("tid")
			}
		}
		v.Tiles[canonical] = &gameplay.SixCampTileState{Tile: canonical, Camp: 102, NPCs: []gameplay.SixCampNPCUnit{}}
		raw, er := json.Marshal(v)
		if er != nil {
			return er
		}
		rs[world].Data["six-camp-peak:map"] = raw
		var army gameplay.SixCampPeakMilitary
		if er = json.Unmarshal(rs[accounts[1]].Data["six-camp-peak:military"], &army); er != nil {
			return er
		}
		army.Troops[1].Home = enemy
		army.Troops[1].Count = 3
		raw, er = json.Marshal(army)
		rs[accounts[1]].Data["six-camp-peak:military"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call(peak, "sixCamp", "fight", map[string]any{"activityId": 815, "tileTid": enemy}, false)
	baseline := call(peak, "sixCamp", "getRecordData", args, true)
	battleMove := call(peak, "sixCamp", "move", map[string]any{"activityId": 815, "soldierType": 1, "pathList": path, "homePathList": back}, true)
	clockMS.Add(3600000)
	battleDetail := call(peer, "sixCamp", "getTileDetail", map[string]any{"activityId": 815, "tileTid": enemy}, true)
	fight := call(peak, "sixCamp", "fight", map[string]any{"activityId": 815, "tileTid": enemy}, true)
	if dtValue(fight, "119147") != 7 {
		t.Fatal("real defender attrition missing", fight)
	}
	fd := fight["data"].(map[string]any)
	if fd["captured"] != true {
		t.Fatal("real capture absent", fight)
	}
	if dtValue(call(peer, "sixCamp", "ping", args, true), "119147") != 0 {
		t.Fatal("defender not depleted")
	}
	replay := call(peak, "sixCamp", "getRecordData", args, true)
	frames := replay["data"].(map[string]any)["list"].([]any)
	if len(frames) < 2 || len(baseline["data"].(map[string]any)["list"].([]any)) != 1 {
		t.Fatal("actual ownership capture absent")
	}
	found := false
	for _, x := range frames[len(frames)-1].(map[string]any)["infoL"].([]any) {
		r := x.(map[string]any)
		id, _ := message.Integer(r["tile"])
		camp, _ := message.Integer(r["camp"])
		if id == enemy && camp == 101 {
			found = true
		}
	}
	if !found {
		t.Fatal("captured target absent in replay")
	}
	call(peak, "sixCamp", "getRecordData", map[string]any{"activityId": 815, "floorId": 10000, "groupId": 2}, false)
	if file := os.Getenv("SIX_PEAK_RECORD_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"baseline": baseline["data"], "replay": replay["data"]})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	personal := call(peak, "sixCamp", "getSelfReport", map[string]any{"activityId": 815}, true)
	defenderReport := call(peer, "sixCamp", "getSelfReport", map[string]any{"activityId": 815}, true)
	cityReport := call(peak, "sixCamp", "getCityReport", map[string]any{"activityId": 815}, true)
	rows := personal["data"].(map[string]any)["reportList"].([]any)
	if len(rows) != 1 || dtValue(personal, fmt.Sprint(gameplay.Key(13005, 139002))) != 3 {
		t.Fatal("actual report merit", personal)
	}
	if len(defenderReport["data"].(map[string]any)["reportList"].([]any)) != 1 {
		t.Fatal("defender report absent")
	}
	call(peak, "sixCamp", "backHome", map[string]any{"activityId": 815}, false)
	for i := 0; i < 3; i++ {
		call(peak, "sixCamp", "getSelfReport", map[string]any{"activityId": 815}, true)
	}
	fresh, e := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if e != nil || gameplay.Get(fresh, gameplay.Key(13005, 139002)) != 3 || len(fresh.Data["six-camp:score"]) != 0 {
		t.Fatal("report minted or ordinary ledger changed", e)
	}
	if file := os.Getenv("SIX_PEAK_REPORT_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"personal": personal["data"], "defender": defenderReport["data"], "city": cityReport["data"]})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	if file := os.Getenv("SIX_PEAK_BATTLE_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"fight": fd, "detail": battleDetail["data"], "move": battleMove["data"], "pushes": observed, "target": enemy})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	_ = pathNotice
	_ = speed

	// Successful login resets the view, and a fresh socket also starts normal.
	call(peak, "user", "login", map[string]any{"token": accounts[0]}, true)
	ctx.MarkChanged(accounts[0])
	if dtValue(heartbeat(peak), "119147") != 777 {
		t.Fatal("login failed to reset view")
	}
	reopened := connect(accounts[0])
	defer reopened.Close()
	ctx.MarkChanged(accounts[0])
	if dtValue(heartbeat(reopened), "119147") != 777 {
		t.Fatal("new socket retained peak view")
	}
	again := call(reopened, "sixCamp", "enter", args, true)
	if dtValue(again, "119147") != 7 {
		t.Fatal("peak reentry lost troops")
	}
	// A successful normal base explicitly restores this window's normal data.
	restored := call(reopened, "sixCamp", "playerBaseData", map[string]any{"activityId": 812}, true)
	if dtValue(restored, "119147") != 777 {
		t.Fatal("normal view restore failed", restored)
	}
	for _, raw := range enter["data"].(map[string]any)["tileInfoList"].([]any) {
		row := raw.(map[string]any)
		tile, _ := message.Integer(row["tileTid"])
		if dtValue(restored, fmt.Sprint(gameplay.Key(38147, tile))) != 0 {
			t.Fatal("stale peak tile camp survived normal view restore", tile)
		}
	}
	// Explicit title ownership fixture follows the preceding real march/duel.
	var titleTile int64
	for _, r := range cfg.Tables["SixCampTile"] {
		if r.N("mapType") == 2 && r.N("city") == 1 && (titleTile == 0 || r.N("tid") < titleTile) {
			titleTile = r.N("tid")
		}
	}
	var period int64
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var v gameplay.SixCampPeakMapState
		if er := json.Unmarshal(rs[world].Data["six-camp-peak:map"], &v); er != nil {
			return er
		}
		period = v.Period
		v.Tiles[titleTile] = &gameplay.SixCampTileState{Tile: titleTile, Camp: 101}
		raw, er := json.Marshal(v)
		rs[world].Data["six-camp-peak:map"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeKing := call(peak, "sixCamp", "getImperialRecord", map[string]any{"activityId": 815}, true)
	if len(beforeKing["data"].(map[string]any)["records"].([]any)) != 0 {
		t.Fatal("early coronation")
	}
	clockMS.Store((period + 144*3600) * 1000)
	crown := call(peak, "sixCamp", "getImperialRecord", map[string]any{"activityId": 815}, true)
	records := crown["data"].(map[string]any)["records"].([]any)
	if len(records) != 1 {
		t.Fatal("missing actual crown", crown)
	}
	pid, _ := message.Integer(records[0].(map[string]any)["playerId"])
	if pid != ids[accounts[0]] {
		t.Fatal("wrong sovereign")
	}
	call(peak, "sixCamp", "getImperialRecord", map[string]any{"activityId": 812}, false)
	call(reopened, "sixCamp", "getImperialRecord", map[string]any{"activityId": 815}, true)
	if file := os.Getenv("SIX_PEAK_IMPERIAL_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"crown": crown["data"], "unionId": 71})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

	spectator := connect(accounts[1])
	defer spectator.Close()
	call(spectator, "sixCamp", "worship", map[string]any{"activityId": 815}, false)
	clockMS.Add(61000)
	call(peak, "sixCamp", "worship", map[string]any{"activityId": 815}, false)
	beforeWorship := call(spectator, "probe", "all", map[string]any{}, true)
	beforeEmperor := call(peak, "probe", "all", map[string]any{}, true)
	award := call(spectator, "sixCamp", "worship", map[string]any{"activityId": 815}, true)
	call(spectator, "sixCamp", "worship", map[string]any{"activityId": 815}, false)
	call(spectator, "sixCamp", "worship", map[string]any{"activityId": 815, "extra": 1}, false)
	after := call(spectator, "sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
	if dtValue(award, fmt.Sprint(gameplay.Key(13005, 101000))) != dtValue(beforeWorship, fmt.Sprint(gameplay.Key(13005, 101000)))+1 {
		t.Fatal("actor award")
	}
	emperorAfter := heartbeat(peak)
	if dtValue(emperorAfter, fmt.Sprint(gameplay.Key(13005, 101000))) != dtValue(beforeEmperor, fmt.Sprint(gameplay.Key(13005, 101000)))+1 {
		t.Fatal("emperor award push", emperorAfter)
	}
	if dtValue(after, fmt.Sprint(gameplay.Key(10147, period*1000))) != 1 {
		t.Fatal("worship receipt", after)
	}
	if file := os.Getenv("SIX_PEAK_WORSHIP_WS_FIXTURE"); file != "" {
		raw, _ := json.Marshal(map[string]any{"award": award["data"], "crown": crown["data"], "period": period})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
