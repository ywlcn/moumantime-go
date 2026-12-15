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

func TestChaosJourneyBootstrapWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("chaos-attack-ws-%d", time.Now().UnixNano())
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
			r.Set(gameplay.Key(2004, 8022), true)
			r.Set(gameplay.Key(13005, 176052), 20)
			r.Set(gameplay.Key(13005, 101000), 2)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 300)
			if r.Account == account {
				r.Set(gameplay.Key(2022, 102001), 1)
			}
			r.Set(gameplay.Key(1024, 1), 102001)
			if er := e.Sync(r); er != nil {
				return er
			}
		}
		actor := roles[account]
		actor.Set(gameplay.Key(2004, 116), 1)
		actor.Set(5015, 1)
		actor.Set(gameplay.Key(13005, 176075), 2)
		roles[peer].Set(gameplay.Key(13005, 176076), 1)
		actor.Set(gameplay.Key(13005, 101000), 10000)
		_, er := e.UnionCommand(roles[world], roles, actor, "create", map[string]any{"name": "混沌测盟", "declare": "隔离测试", "flag": 1, "randAdd": true})
		if er != nil {
			return er
		}
		roles[peer].Set(gameplay.Key(2004, 116), 1)
		roles[peer].Set(5015, 1)
		roles[peer].Set(gameplay.Key(13005, 101000), 10000)
		_, er = e.UnionCommand(roles[world], roles, roles[peer], "randomJoin", map[string]any{"unionId": gameplay.Get(actor, 1052)})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerChaosJourneyHelp(reg, world)
	m.registerChaosJourneyRumor(reg, world)
	m.registerActivityRankList(reg, world)
	m.registerActivities(reg)
	m.registerChaosJourneyExploreWorld(reg, world)
	m.registerChaosJourneyCities(reg, world)
	m.registerChaosJourneyCityInfo(reg, world)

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
	wires := map[string]string{}
	pushCount := 0
	floorPushCount := 0
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == -3 {
				code, _ := message.Integer(v["opCode"])
				if code == 2700076 {
					raw, _ := msgpack.Marshal(v)
					wires["exchangeSync"] = base64.StdEncoding.EncodeToString(raw)
					pushCount++
				}
				if code == 2760125 {
					floorPushCount++
					raw, _ := msgpack.Marshal(v)
					wires["floorSync"] = base64.StdEncoding.EncodeToString(raw)
				}
				if code == 2760126 {
					raw, _ := msgpack.Marshal(v)
					wires["floorChange"] = base64.StdEncoding.EncodeToString(raw)
				}
				if code == 2700077 {
					raw, _ := msgpack.Marshal(v)
					wires["helpNotify"] = base64.StdEncoding.EncodeToString(raw)
				}
				if code == 2760121 {
					pushCount++
					raw, _ := msgpack.Marshal(v)
					wires["fightNotify"] = base64.StdEncoding.EncodeToString(raw)
				}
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
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": func() string {
			if op == "detail" {
				return "activity"
			}
			if op == "list" {
				return "rank"
			}
			return "chaosJourney"
		}(), "op": op, "data": data})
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

	q := map[string]any{"activityId": 818}
	ex := map[string]any{"activityId": 818, "useCnt": 1, "maxWonderTid": 0, "energyNum": 0}
	attack := map[string]any{"activityId": 818, "energyNum": 1}
	call(a, "detail", q, true)
	call(a, "cityWarInfo", map[string]any{"activityId": 818, "cityWarEnergy": 0}, true)
	call(a, "enter", q, true)
	call(b, "enter", q, true)
	call(a, "helpList", q, true)
	if rows := call(a, "logRumor", q, true)["data"].(map[string]any)["itemList"].([]any); len(rows) != 0 {
		t.Fatal("invented public history", rows)
	}
	for i := 0; i < 3; i++ {
		call(a, "explore", ex, true)
		if i < 2 {
			call(a, "executeEvent", attack, true)
		}
	}
	call(a, "eventAction", map[string]any{"activityId": 818, "action": 0}, false)
	call(a, "eventAction", map[string]any{"activityId": 818, "action": 1}, true)
	wires["eventActionSeek"] = wires["eventAction"]
	call(a, "eventAction", map[string]any{"activityId": 818, "action": 1}, false)
	list := call(b, "helpList", q, true)["data"].(map[string]any)
	wires["helpListActive"] = wires["helpList"]
	row := list["helpList"].([]any)[0].(map[string]any)
	created, _ := message.Integer(row["createTime"])
	owner := roles[account].ID
	assist := map[string]any{"activityId": 818, "ownerId": owner, "createTime": created}
	claim := map[string]any{"activityId": 818, "createTime": created}
	call(a, "helpAssist", assist, false)
	call(b, "helpAssist", map[string]any{"activityId": 818, "ownerId": owner, "createTime": created + 1}, false)
	call(a, "helpClaim", claim, false)
	call(b, "helpAssist", assist, true)
	call(a, "helpList", q, true)
	wires["helpListDone"] = wires["helpList"]
	call(b, "helpAssist", assist, false)
	call(a, "executeEvent", attack, false)
	if wires["helpNotify"] == "" {
		t.Fatal("owner missed actual help notification")
	}
	call(a, "helpClaim", claim, true)
	call(a, "helpClaim", claim, false)
	a.Close()
	a = connect(account)
	defer a.Close()
	call(a, "enter", q, true)
	call(a, "helpClaim", claim, false)
	for i := 0; i < 3; i++ {
		call(a, "explore", ex, true)
		if i < 2 {
			call(a, "executeEvent", attack, true)
		}
	}
	call(a, "eventAction", map[string]any{"activityId": 818, "action": 2}, true)
	call(a, "eventAction", map[string]any{"activityId": 818, "action": 2}, false)
	call(a, "helpList", q, true)
	v := call(a, "logRumor", q, true)["data"].(map[string]any)
	if len(v["itemList"].([]any)) != 1 {
		t.Fatal("fake private cave rumor", v)
	}
	call(b, "logRumor", q, true)
	call(a, "logRumor", map[string]any{"activityId": 819}, false)
	call(a, "logRumor", map[string]any{"activityId": 818, "playerId": roles[peer].ID}, false)

	rankArgs := map[string]any{"activityId": 818, "rankType": 2210, "bigRankType": 0}
	rv := call(a, "list", rankArgs, true)["data"].(map[string]any)["rankMsg"].(map[string]any)
	if rv["myValue"] != "5" {
		t.Fatal("rank missed help/caves", rv)
	}
	wires["exploreRank"] = wires["list"]
	now = now.Add(5 * 24 * time.Hour)
	call(a, "explore", ex, false)
	call(a, "executeEvent", attack, false)
	call(a, "helpClaim", claim, false)
	call(a, "helpList", q, true)
	call(a, "enter", q, true)
	rv = call(a, "list", rankArgs, true)["data"].(map[string]any)["rankMsg"].(map[string]any)
	if rv["myValue"] != "5" {
		t.Fatal("final score moved", rv)
	}
	if p := os.Getenv("CHAOS_BOOTSTRAP_WIRE"); p != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_ = pushCount
	_ = floorPushCount
}
