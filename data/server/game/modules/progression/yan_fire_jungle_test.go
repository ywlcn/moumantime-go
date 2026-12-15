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

func TestYanFireJungleWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-jungle-ws-%d", time.Now().UnixNano())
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
	m.registerYanFireJungleWorld(reg, world)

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
		write(c, map[string]any{"": seq, "mod": "yanFire", "op": op, "data": data})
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
	obj := map[string]any{"activityId": 813}
	claim := map[string]any{"activityId": 813, "index": 1}
	call(a, "settleJungleReward", claim, false)
	r, err := store.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	camp := gameplay.Get(r, 16195)
	home := cfg.Get("YanFireCamp", camp).N("born_city")
	path := []int64{}
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 && len(path) == 0 {
		candidate := queue[0]
		queue = queue[1:]
		last := candidate[len(candidate)-1]
		for _, raw := range cfg.Get("YanFireCity", last).A("connect_city") {
			id := gameconfig.Number(raw)
			row := cfg.Get("YanFireCity", id)
			if row == nil || seen[id] || row.N("type") == 1 && row.N("init_camp") != camp {
				continue
			}
			if row.N("type") == 7 {
				front := id*10000 + last
				if cfg.Get("YanFireCity", front) != nil {
					path = append(append([]int64{}, candidate...), front)
					break
				}
			} else {
				seen[id] = true
				queue = append(queue, append(append([]int64{}, candidate...), id))
			}
		}
	}
	if len(path) == 0 {
		t.Fatal("no actual jungle approach")
	}
	call(a, "summon", map[string]any{"activityId": 813, "summonList": []any{map[string]any{"soldierType": 1, "count": 100}}}, true)
	call(a, "move", map[string]any{"activityId": 813, "soldierType": 1, "pathList": path, "homePathList": path}, true)
	now = now.Add(time.Duration(len(path)+61) * time.Second)
	call(a, "getJungleRank", obj, true)
	call(b, "getJungleRecord", obj, true)
	call(a, "settleJungleReward", claim, true)
	call(a, "settleJungleReward", claim, false)
	call(b, "settleJungleReward", claim, true)
	c := connect(account)
	defer c.Close()
	call(c, "settleJungleReward", claim, false)
	for _, account := range []string{account, peer} {
		r, err := store.LoadOrCreate(account, initial[account])
		if err != nil {
			t.Fatal(err)
		}
		if gameplay.Get(r, 46195) != 1 || gameplay.Get(r, 60195) != 1 || gameplay.Get(r, gameplay.Key(13005, 101000)) < 10 {
			t.Fatal("winning camp member reward/projection missing")
		}
	}
	if path := os.Getenv("YAN_FIRE_JUNGLE_WIRE_OUT"); path != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
