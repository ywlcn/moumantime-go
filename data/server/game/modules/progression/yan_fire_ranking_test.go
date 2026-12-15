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
	"testing"
	"time"
)

func TestYanFireRankingWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-rank-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	enemy := prefix + "-enemy"
	initial[enemy] = func() *storage.Role {
		r := user.Initial(enemy)
		r.ID = user.Initial(account).ID + 1
		r.Set(1001, r.ID)
		return r
	}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, key := range []string{account, peer, enemy} {
			r := roles[key]
			r.Set(gameplay.Key(2004, 5038), 1)
			r.Set(gameplay.Key(1022, giant), 1)
			r.Set(gameplay.Key(52099, giant), 100000000)
			r.Set(gameplay.Key(13005, 161001), 1)
		}
		r, p := roles[account], roles[peer]
		u, err := gameplay.ReadUnions(roles[world])
		if err != nil {
			return err
		}
		u.Guilds[r.ID] = &gameplay.UnionData{ID: r.ID, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}, p.ID: {ID: p.ID, Account: peer, Job: 4}}}
		enemyRole := roles[enemy]
		u.Guilds[enemyRole.ID] = &gameplay.UnionData{ID: enemyRole.ID, Leader: enemyRole.ID, Members: map[int64]gameplay.UnionMember{enemyRole.ID: {ID: enemyRole.ID, Account: enemy, Job: 1}}}
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		if roles[world].Data == nil {
			roles[world].Data = map[string]json.RawMessage{}
		}
		roles[world].Data["unions"] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerYanFireBaseWorld(reg, world)
	m.registerYanFireBattleWorld(reg, world)
	m.registerYanFireEconomyWorld(reg, world)
	m.registerYanFireSettlementWorld(reg, world)
	m.registerYanFireScoreboardWorld(reg, world)
	for _, op := range []string{"getRank", "rankState", "getRankReward", "getCommonRankReward"} {
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.yanFireRanking(s, q, world)
		})
	}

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
	server := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer server.Close()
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
	wires := map[string]string{}
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		module := "yanFire"
		switch op {
		case "getRank", "rankState", "getRankReward", "getCommonRankReward":
			module = "activity"
		}
		write(c, map[string]any{"": seq, "mod": module, "op": op, "data": data})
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
	call(a, "enter", 813, true)
	call(b, "enter", 813, true)
	call(a, "summon", map[string]any{"activityId": 813, "summonList": []any{map[string]any{"soldierType": 1, "count": 100}}}, true)
	call(a, "move", map[string]any{"activityId": 813, "soldierType": 1, "pathList": []any{1075, 1074, 1070}, "homePathList": []any{}}, true)
	now = now.Add(62 * time.Second)
	call(a, "ping", 813, true)
	call(a, "getDayScore", map[string]any{"activityId": 813, "campId": 1}, true)
	call(a, "getCampRank", map[string]any{"activityId": 813, "round": 1}, true)
	call(a, "getTileScoreRank", map[string]any{"activityId": 813, "tileTid": 1070}, true)
	call(a, "getRankReward", map[string]any{"activityId": 813, "rankTid": 1601}, false)
	now = time.Date(2026, 10, 23, 3, 0, 0, 0, time.UTC)
	for _, kind := range []int64{1601, 1602, 1603} {
		call(a, "getRank", map[string]any{"activityId": 813, "rankTid": kind}, true)
		call(a, "rankState", map[string]any{"activityId": 813, "rankType": kind}, true)
		call(a, "getCommonRankReward", map[string]any{"activityId": 813, "rankType": kind, "param": nil}, true)
		call(a, "getRankReward", map[string]any{"activityId": 813, "rankTid": kind}, false)
		call(a, "rankState", map[string]any{"activityId": 813, "rankType": kind}, true)
	}
	call(b, "getRankReward", map[string]any{"activityId": 813, "rankTid": 1602}, true)
	call(b, "getRankReward", map[string]any{"activityId": 813, "rankTid": 1601}, false)
	obj := map[string]any{"activityId": 813}
	call(a, "getJobList", obj, true)
	call(a, "getPlayerData", 813, true)
	call(a, "getJobAppointList", map[string]any{"activityId": 813, "all": true, "sameCamp": true, "findUnionId": nil, "findText": ""}, true)
	appointment := map[string]any{"activityId": 813, "job": 2, "roleId": roles[peer].ID}
	call(b, "appointJob", appointment, false)
	call(a, "appointJob", appointment, true)
	write(b, "p")
	for {
		v := read(b)
		if v["t"] != nil {
			found := false
			if dt, ok := v["changed"].([]any); ok {
				for i := 0; i+1 < len(dt); i += 2 {
					k, _ := message.Integer(dt[i])
					n, _ := message.Integer(dt[i+1])
					if k == gameplay.Key(37195, 813) && n == 2 {
						found = true
					}
				}
			}
			if !found {
				t.Fatal("actual peer websocket missed appointment", v)
			}
			break
		}
	}
	call(b, "getLittleReward", obj, true)
	call(b, "getLittleReward", obj, false)
	call(b, "worship", obj, true)
	call(b, "normalWorship", obj, true)
	call(a, "collectReward", obj, false)
	call(a, "appointJob", map[string]any{"activityId": 813, "job": 6, "roleId": roles[enemy].ID}, true)
	call(a, "collectReward", obj, true)
	call(a, "collectReward", obj, false)
	// A third connection to the member account must observe the committed receipt.
	c := connect(peer)
	defer c.Close()
	call(c, "getLittleReward", obj, false)
	call(c, "normalWorship", obj, false)
	if path := os.Getenv("YAN_FIRE_RANKING_WIRE_OUT"); path != "" {
		data, _ := json.Marshal(wires)
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
