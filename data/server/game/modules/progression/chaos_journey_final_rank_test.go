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

func TestChaosJourneyFinalRankWebSockets(t *testing.T) {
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
			r.Set(gameplay.Key(13005, 176050), 2)
			r.Set(gameplay.Key(13005, 101000), 2)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 300)
			if r.Account == account {
				r.Set(gameplay.Key(2022, 102001), 300)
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
		_, er = e.UnionCommand(roles[world], roles, roles[peer], "create", map[string]any{"name": "混沌敌盟", "declare": "隔离测试", "flag": 1, "randAdd": true})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerChaosJourneyCityBattle(reg, world)
	m.registerChaosJourneyCityReports(reg, world)
	m.registerChaosJourneyCityRoster(reg, world)
	m.registerChaosJourneyCityScore(reg, world)
	m.registerChaosJourneyFinalRank(reg, world)
	m.registerActivityRankList(reg, world)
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

	call(a, "worship", map[string]any{"activityId": 818}, false)
	own, target := gameplay.Get(roles[account], 1052), gameplay.Get(roles[peer], 1052)
	q := map[string]any{"activityId": 818, "targetUnionId": target, "cityWarEnergy": 0}
	call(a, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": target, "cityWarEnergy": 1}, false)
	call(a, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": own, "cityWarEnergy": 0}, false)
	call(a, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": 99999999, "cityWarEnergy": 0}, false)
	call(a, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": target, "cityWarEnergy": 0, "damage": 999}, false)
	call(a, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": "bad", "cityWarEnergy": 0}, false)
	call(a, "cityWarInfo", map[string]any{"activityId": 818, "cityWarEnergy": 0}, true)
	call(a, "cityWarCityList", map[string]any{"activityId": 818, "tier": 1, "groupId": 1}, true)
	v := call(a, "cityWarAttack", q, true)["data"].(map[string]any)
	if n, _ := message.Integer(v["damage"]); n != 1000 {
		t.Fatal(v)
	}
	if n, _ := message.Integer(v["killSoldier"]); n != 1 {
		t.Fatal(v)
	}
	if v["targetCurHp"] != "0" {
		t.Fatal(v)
	}
	call(a, "cityWarAttack", q, false)
	call(b, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": own, "cityWarEnergy": 0}, true)
	call(b, "cityWarAttack", map[string]any{"activityId": 818, "targetUnionId": own, "cityWarEnergy": 0}, false)
	// Relogin reads the authoritative zero HP, and a repeated attack refuses.
	a.Close()
	a = connect(account)
	defer a.Close()
	call(a, "cityWarAttack", q, false)
	final := call(a, "cityWarCityList", map[string]any{"activityId": 818, "tier": 1, "groupId": 1}, true)["data"].(map[string]any)
	for _, v := range final["cityList"].([]any) {
		if v.(map[string]any)["curHp"] != "0" {
			t.Fatal(final)
		}
	}

	// Both sides attacked once through real business WS before these reports.
	call(a, "cityWarInfo", map[string]any{"activityId": 818, "cityWarEnergy": 0}, true)
	call(a, "cityWarReport", map[string]any{"activityId": 818, "type": 1}, true)
	wires["attackReport"] = wires["cityWarReport"]
	call(a, "cityWarReport", map[string]any{"activityId": 818, "type": 2}, true)
	wires["defenseReport"] = wires["cityWarReport"]
	call(a, "cityWarUnionContribution", map[string]any{"activityId": 818, "unionId": 0}, true)
	call(b, "cityWarReport", map[string]any{"activityId": 818, "type": 1}, true)
	call(b, "cityWarUnionContribution", map[string]any{"activityId": 818, "unionId": own}, true)
	call(a, "cityWarReport", map[string]any{"activityId": 818, "type": 0}, false)
	call(a, "cityWarReport", map[string]any{"activityId": 818, "type": 3}, false)
	call(a, "cityWarUnionContribution", map[string]any{"activityId": 818, "unionId": 99999999}, false)
	call(a, "cityWarReport", map[string]any{"activityId": 818, "type": 1, "rank": 1}, false)

	call(a, "cityWarGroupInfo", map[string]any{"activityId": 818, "tier": 1, "groupId": 1}, true)
	call(a, "cityWarDefense", map[string]any{"activityId": 818, "cityWarEnergy": 0}, true)
	call(a, "cityWarGroupInfo", map[string]any{"activityId": 818, "tier": 2, "groupId": 1}, false)
	call(a, "cityWarGroupInfo", map[string]any{"activityId": 818, "tier": 1, "groupId": 999999}, false)
	call(a, "cityWarDefense", map[string]any{"activityId": 818, "cityWarEnergy": 1}, false)
	call(a, "cityWarDefense", map[string]any{"activityId": 818, "cityWarEnergy": 0, "power": 99}, false)
	call(b, "cityWarDefense", map[string]any{"activityId": 818, "cityWarEnergy": 0}, true)

	call(a, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": own}, true)
	call(a, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": target}, true)
	call(a, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": 0}, false)
	call(a, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": 9999999}, false)
	call(a, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": own, "rank": 1}, false)
	call(b, "cityWarUnionScoreDetail", map[string]any{"activityId": 818, "unionId": own}, true)

	call(a, "list", map[string]any{"activityId": 818, "rankType": 2211, "bigRankType": 0}, true)
	wires["unionRank"] = wires["list"]
	call(a, "list", map[string]any{"activityId": 818, "rankType": 2212, "bigRankType": 0}, true)
	wires["personalRank"] = wires["list"]
	call(a, "list", map[string]any{"activityId": 818, "rankType": 2210, "bigRankType": 0}, true)
	call(a, "list", map[string]any{"activityId": 818, "rankType": 2211, "bigRankType": 1}, false)
	now = now.Add(5 * 24 * time.Hour)
	worshipResult := call(a, "worship", map[string]any{"activityId": 818}, true)
	foundTime := false
	dt, _ := worshipResult["changed"].([]any)
	for i := 0; i < len(dt); i += 2 {
		if fmt.Sprint(dt[i]) == "14326" {
			v, _ := message.Integer(dt[i+1])
			foundTime = v == now.Unix()
		}
	}
	if !foundTime {
		t.Fatal("missing authoritative worship timestamp", worshipResult)
	}
	call(a, "worship", map[string]any{"activityId": 818}, false)
	call(a, "worship", map[string]any{"activityId": 819}, false)
	call(a, "worship", map[string]any{"activityId": 818, "championId": 1}, false)
	call(b, "worship", map[string]any{"activityId": 818}, true)
	call(a, "list", map[string]any{"activityId": 818, "rankType": 2211}, true)
	wires["frozenRank"] = wires["list"]
	if p := os.Getenv("CHAOS_FINAL_WIRE"); p != "" {
		raw, _ := json.Marshal(wires)
		if err := os.WriteFile(p, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_ = pushCount
	_ = floorPushCount
}
