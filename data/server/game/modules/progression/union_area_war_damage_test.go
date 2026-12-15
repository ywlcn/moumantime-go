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

func TestUnionAreaWarDamageWebSockets(t *testing.T) {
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
	world := fmt.Sprintf("territory-damage-ws-%d-world", stamp)
	accounts := []string{fmt.Sprintf("territory-damage-ws-%d-a", stamp), fmt.Sprintf("territory-damage-ws-%d-b", stamp), fmt.Sprintf("territory-damage-ws-%d-foreign", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1, accounts[2]: stamp/1000 + 2}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(5001, 1)
		r.Set(1061, 17)
		if acc == accounts[2] {
			r.Set(1061, 17)
		}
		r.Set(gameplay.Key(2004, 1022), 1)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 100)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(1022, 102002), 1)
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
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{1071: {ID: 1071, Name: "Peak WS", Leader: ids[accounts[0]], Members: map[int64]gameplay.UnionMember{}}}}
		for _, a := range accounts {
			if a == accounts[2] {
				continue
			}
			u.Guilds[1071].Members[ids[a]] = gameplay.UnionMember{ID: ids[a], Account: a}
		}
		u.Guilds[1072] = &gameplay.UnionData{ID: 1072, Name: "Other realm", Leader: ids[accounts[2]], Members: map[int64]gameplay.UnionMember{ids[accounts[2]]: {ID: ids[accounts[2]], Account: accounts[2]}}}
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
	m.registerUnionAreaWarScene(reg, world)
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
	a, b, enemy := connect(accounts[0]), connect(accounts[1]), connect(accounts[2])
	defer a.Close()
	defer b.Close()
	defer enemy.Close()
	args := map[string]any{"activityId": 820, "defendUnionId": 1072, "dataType": 0, "currentDefender": nil}
	request := map[string]any{"activityId": 820, "defendUnionId": 1072}
	call(a, "unionareawar", "fight_scene", args, false)
	day := (now.Unix() + 28800) / 86400
	p := (day-(day+3)%7)*86400 - 28800
	fieldArgs := map[string]any{"activityId": 820, "groupId": 0, "rankId": 0}
	clockMS.Store((p + 24*3600) * 1000)
	prepared := call(a, "unionareawar", "stronghold_list", fieldArgs, true)
	call(a, "unionareawar", "leave", map[string]any{"activityId": 820}, true)
	clockMS.Store((p + 49*3600) * 1000)
	detail := call(a, "activity", "detail", map[string]any{"activityId": 820}, true)
	initialField := call(a, "unionareawar", "stronghold_list", fieldArgs, true)
	call(a, "unionareawar", "stronghold_list", map[string]any{"activityId": 820, "groupId": 99, "rankId": 1}, false)
	call(a, "probe", "all", map[string]any{}, true)
	initial := call(a, "unionareawar", "fight_scene", args, true)
	challenged := call(a, "unionareawar", "call", request, true)
	selected := call(a, "unionareawar", "fight_scene", args, true)
	other := call(b, "unionareawar", "fight_scene", args, true)
	call(enemy, "unionareawar", "call", request, false)
	call(b, "unionareawar", "call", request, true)
	selectedField := call(a, "unionareawar", "stronghold_list", fieldArgs, true)
	call(a, "unionareawar", "leave", map[string]any{"activityId": 820}, true)
	attacks := []any{}
	fields := []any{}
	attackArgs := map[string]any{"activityId": 820, "defendUnionId": 1072, "defendId": ids[accounts[2]]}
	for i := 0; i < 20; i++ {
		conn := a
		if i%2 == 1 {
			conn = b
		}
		out := call(conn, "unionareawar", "attack", attackArgs, true)
		attacks = append(attacks, out)
		fields = append(fields, call(conn, "unionareawar", "stronghold_list", fieldArgs, true))
		data := out["data"].(map[string]any)
		ret, _ := message.Integer(data["ret"])
		if ret == 6005 {
			break
		}
		if ret != 0 {
			t.Fatalf("attack ret: %v", out)
		}
		if out["changed"] == nil {
			t.Fatalf("missing committed attributes: %v", out)
		}
	}
	late := call(a, "unionareawar", "attack", attackArgs, true)
	if ret, _ := message.Integer(late["data"].(map[string]any)["ret"]); ret != 6005 {
		t.Fatalf("city not destroyed: %v", late)
	}

	memberDamage := call(a, "unionareawar", "union_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, true)
	groupDamage := call(a, "unionareawar", "union_group_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, true)
	enemyMemberDamage := call(enemy, "unionareawar", "union_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, true)
	call(a, "unionareawar", "union_damage_info", map[string]any{"activityId": 820, "unionId": 99999}, false)
	call(a, "probe", "all", map[string]any{}, true)
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u, er := gameplay.ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[1071].Members, ids[accounts[1]])
		raw, er := json.Marshal(u)
		if er != nil {
			return er
		}
		rs[world].Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	formerMemberDamage := call(a, "unionareawar", "union_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, true)
	call(b, "unionareawar", "union_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, false)
	call(b, "probe", "all", map[string]any{}, true)
	a.Close()
	a = connect(accounts[0])
	defer a.Close()
	reopened := call(a, "unionareawar", "fight_scene", args, true)
	fieldReopened := call(a, "unionareawar", "stronghold_list", fieldArgs, true)
	damageReopened := call(a, "unionareawar", "union_group_damage_info", map[string]any{"activityId": 820, "unionId": 1071}, true)
	args["currentDefender"] = ids[accounts[2]]
	call(a, "unionareawar", "fight_scene", args, false)
	call(a, "probe", "all", map[string]any{}, true)
	args["currentDefender"] = nil
	args["dataType"] = 1
	call(a, "unionareawar", "fight_scene", args, false)
	clockMS.Store((p + 64*3600) * 1000)
	call(a, "unionareawar", "call", request, false)
	call(a, "probe", "all", map[string]any{}, true)
	if path := os.Getenv("UNION_AREA_WAR_DAMAGE_WS_FIXTURE"); path != "" {
		raw, _ := json.MarshalIndent(map[string]any{"memberDamage": memberDamage, "groupDamage": groupDamage, "enemyMemberDamage": enemyMemberDamage, "formerMemberDamage": formerMemberDamage, "damageReopened": damageReopened, "prepared": prepared, "initialField": initialField, "selectedField": selectedField, "fields": fields, "fieldReopened": fieldReopened, "attacks": attacks, "late": late, "activityDetail": detail, "initial": initial, "challenged": challenged, "selected": selected, "other": other, "reopened": reopened}, "", "  ")
		if er := os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
