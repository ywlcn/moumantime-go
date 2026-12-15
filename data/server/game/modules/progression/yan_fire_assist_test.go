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

func TestYanFireAssistWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-assist-ws-%d", time.Now().UnixNano())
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
			r.Set(gameplay.Key(52099, giant), 1)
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
	m.registerYanFireAssistWorld(reg, world)
	m.registerChat(reg)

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
	chatPushes := []map[string]any{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			if op, _ := message.Integer(v["opCode"]); op == 111 {
				chatPushes = append(chatPushes, v)
			}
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
	r, err := store.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	camp := gameplay.Get(r, 16195)
	wire := fmt.Sprintf("3-813,%d", camp)
	chat := func(c *websocket.Conn, room string, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "chat", "op": "pull", "data": map[string]any{"roomId": room}})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatal(v)
		}
		return v
	}
	chat(b, wire, true)
	chat(b, fmt.Sprintf("3-813,%d", camp%3+1), false)
	tile := cfg.Get("YanFireCamp", camp).N("born_city")
	obj := map[string]any{"activityId": 813, "tileTid": tile}
	call(a, "assist", obj, true)
	call(a, "assist", obj, false)
	call(b, "ping", 813, true)
	write(b, "p")
	var pushed map[string]any
	if len(chatPushes) > 0 {
		pushed = chatPushes[len(chatPushes)-1]
	}
	for i := 0; i < 20 && pushed == nil; i++ {
		v := read(b)
		if op, _ := message.Integer(v["opCode"]); op == 111 {
			pushed = v
			break
		}
	}
	if pushed == nil {
		t.Fatal("peer did not receive camp assist")
	}
	raw, err := msgpack.Marshal(pushed)
	if err != nil {
		t.Fatal(err)
	}
	wires["chatPush"] = base64.StdEncoding.EncodeToString(raw)
	data, ok := pushed["data"].(map[string]any)
	if !ok {
		t.Fatal(pushed)
	}
	list, ok := data["dataList"].([]any)
	if !ok || len(list) != 1 {
		t.Fatal(data)
	}
	msg, ok := list[0].(map[string]any)
	if !ok {
		t.Fatal(list)
	}
	if typ, _ := message.Integer(msg["contentType"]); typ != 13 || msg["roomId"] != wire || msg["content"] != fmt.Sprintf("1|%d|1001|%d", camp, tile) {
		t.Fatal(msg)
	}
	c := connect(account)
	defer c.Close()
	call(c, "assist", obj, false)
	history := chat(c, wire, true)
	raw, _ = msgpack.Marshal(history)
	wires["chatPull"] = base64.StdEncoding.EncodeToString(raw)
	if path := os.Getenv("YAN_FIRE_ASSIST_WIRE_OUT"); path != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
