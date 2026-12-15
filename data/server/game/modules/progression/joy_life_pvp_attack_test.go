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

func TestJoyLifePVPAttackWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-attack-ws-%d", time.Now().UnixNano())
	world, account, peer, observer := prefix+"-world", prefix+"-actor", prefix+"-peer", prefix+"-observer"
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }, observer: func() *storage.Role { return user.Initial(observer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			if r.Account == world {
				continue
			}
			r.Set(gameplay.Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(gameplay.Key(13005, 101000), 10000)
			r.Set(1061, 1)
			if r.Account == peer {
				r.ID = roles[account].ID + 1
			}
			if r.Account == observer {
				r.ID = roles[account].ID + 4
			}
			r.Set(gameplay.Key(2004, 5150), true)
		}
		var flag int64
		for _, r := range cfg.Tables["UnionFlag"] {
			if r.N("limit_lv") == 0 && r.N("item") == 0 {
				flag = r.N("tid")
				break
			}
		}
		if _, er := e.UnionCommand(roles[world], roles, roles[account], "create", map[string]any{"name": "治理双端", "declare": "双端真实联盟", "flag": flag, "randAdd": true}); er != nil {
			return er
		}
		u, er := gameplay.ReadUnions(roles[world])
		if er != nil {
			return er
		}
		gid := u.ForRole(roles[account].ID).ID
		for _, name := range []string{peer, observer} {
			if _, er = e.UnionCommand(roles[world], roles, roles[name], "askJoin", map[string]any{"unionId": gid}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerJoyLifePractice(reg)
	m.registerJoyLifeEnergy(reg)
	m.registerJoyLifeEquipment(reg)
	m.registerJoyLifePVE(reg)
	m.registerJoyLifeEvents(reg)
	m.registerJoyLifeProfile(reg)
	m.registerJoyLifeMount(reg, world)
	m.registerJoyLifeGovernance(reg, world)
	m.registerJoyLifePVPEntry(reg, world)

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
	gatewayHandler := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gatewayHandler.ServeHTTP(w, r)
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

	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			if code, _ := message.Integer(v["opCode"]); code == 214179 {
				raw, _ := msgpack.Marshal(v)
				wires["activityPush"] = base64.StdEncoding.EncodeToString(raw)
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
	a, b, c := connect(account), connect(peer), connect(observer)
	defer c.Close()
	defer a.Close()
	defer b.Close()
	seq := int64(2)
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "joyLife", "op": op, "data": data})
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
	obj := map[string]any{"activityId": 814}
	call(a, "getUserDataForEnterActivity", obj, true)
	call(b, "getUserDataForEnterActivity", obj, true)
	call(a, "enterSectMount", obj, true)
	call(b, "enterSectMount", obj, true)
	call(c, "getUserDataForEnterActivity", obj, true)
	call(c, "enterSectMount", obj, true)

	call(a, "enterPvp", obj, true)
	call(b, "enterPvp", obj, true)
	call(c, "enterPvp", obj, true)
	place := map[string]any{"activityId": 814, "placeId": 5}
	call(a, "enterPlace", place, true)
	call(b, "enterPlace", place, true)
	call(c, "enterPlace", place, true)
	waitPush := func(c *websocket.Conn, opcode int64, name string) {
		t.Helper()
		write(c, "p")
		for {
			v := read(c)
			code, _ := message.Integer(v["opCode"])
			if code == opcode {
				raw, _ := msgpack.Marshal(v)
				wires[name] = base64.StdEncoding.EncodeToString(raw)
				return
			}
		}
	}

	attack := map[string]any{"activityId": 814, "attackUserId": roles[peer].ID}
	call(a, "attack", map[string]any{"activityId": 814, "attackUserId": roles[observer].ID}, false)
	peers := make([]*websocket.Conn, 12)
	for i := range peers {
		peers[i] = connect(account)
		defer peers[i].Close()
	}
	for _, v := range peers {
		write(v, map[string]any{"": int64(100), "mod": "joyLife", "op": "attack", "data": attack})
	}
	wins := 0
	for _, v := range peers {
		msg := response(v, 100)
		if msg["code"] == nil {
			wins++
			raw, _ := msgpack.Marshal(msg)
			wires["attack"] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	if wins != 1 {
		t.Fatal("multiple concurrent damage", wins)
	}
	waitPush(b, 214182, "victimPush")
	waitPush(c, 214188, "observerPush")
	now = now.Add(time.Second)
	var msg map[string]any
	for i := 0; i < 20; i++ {
		msg = call(a, "attack", attack, true)
		hit := msg["data"].(map[string]any)["attack"].(map[string]any)
		waitPush(b, 214182, "victimPush")
		waitPush(c, 214188, "observerPush")
		if gameconfig.Number(hit["attackedHp"]) == 0 {
			break
		}
		now = now.Add(time.Second)
	}
	if gameconfig.Number(msg["data"].(map[string]any)["attack"].(map[string]any)["attackedHp"]) != 0 {
		t.Fatal("failed to kill")
	}
	call(a, "attack", attack, false)
	call(b, "enterPlace", place, false)
	call(b, "getPvpInfo", obj, true)
	reconnect := connect(peer)
	defer reconnect.Close()
	dead := call(reconnect, "enterPvp", obj, true)["data"].(map[string]any)["pvpUserData"].(map[string]any)
	if gameconfig.Number(dead["property"].(map[string]any)["hp"]) != 0 {
		t.Fatal("reconnect healed")
	}
	now = now.Add(10 * time.Second)
	call(reconnect, "enterPlace", map[string]any{"activityId": 814, "placeId": dead["campId"]}, true)
	if file := os.Getenv("JOY_ATTACK_WIRE_OUT"); file != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
