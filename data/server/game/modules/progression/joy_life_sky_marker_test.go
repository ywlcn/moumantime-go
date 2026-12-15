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

func TestJoyLifeSkyGovernanceMarkerWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("sky-marker-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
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
		if _, er = e.UnionCommand(roles[world], roles, roles[peer], "askJoin", map[string]any{"unionId": gid}); er != nil {
			return er
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerJoyLifePractice(reg)
	m.registerJoyLifeCivilization(reg)
	m.registerJoyLifeEnergy(reg)
	m.registerJoyLifeEquipment(reg)
	m.registerJoyLifePVE(reg)
	m.registerJoyLifeEvents(reg)
	m.registerJoyLifeProfile(reg)
	m.registerJoyLifeMount(reg, world)
	m.registerJoyLifeGovernance(reg, world)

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
	defer func() { server.Close(); handlers.Wait() }()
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
	obj := map[string]any{"activityId": 817}
	call(a, "getUserDataForEnterActivity", obj, true)
	call(b, "getUserDataForEnterActivity", obj, true)
	call(a, "enterSectMount", obj, true)
	call(b, "enterSectMount", obj, true)
	call(a, "getCampServer", obj, true)
	call(a, "getCampUserList", obj, true)
	appoint := map[string]any{"activityId": 817, "minorUserId": roles[peer].ID}
	call(b, "appointMinorUser", appoint, false)
	peers := make([]*websocket.Conn, 12)
	for i := range peers {
		peers[i] = connect(account)
		defer peers[i].Close()
	}
	for _, c := range peers {
		write(c, map[string]any{"": int64(100), "mod": "joyLife", "op": "appointMinorUser", "data": appoint})
	}
	wins := 0
	for _, c := range peers {
		v := response(c, 100)
		if v["code"] == nil {
			wins++
			raw, _ := msgpack.Marshal(v)
			wires["appointMinorUser"] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	if wins != 1 {
		t.Fatal("duplicate appointment", wins)
	}
	write(b, "p")
	for {
		v := read(b)
		opcode, _ := message.Integer(v["opCode"])
		if opcode != 214181 {
			continue
		}
		camp := v["data"].(map[string]any)["camp"].(map[string]any)
		minor, _ := camp["minorUser"].(map[string]any)
		if gameconfig.Number(minor["userId"]) != roles[peer].ID {
			continue
		}
		raw, _ := msgpack.Marshal(v)
		wires["campPush"] = base64.StdEncoding.EncodeToString(raw)
		break
	}

	call(a, "markPlace", map[string]any{"activityId": 817, "placeId": 101}, false)
	call(a, "markPlace", map[string]any{"activityId": 817, "placeId": 13}, true)
	call(b, "markPlace", map[string]any{"activityId": 817, "placeId": 13}, false)
	call(a, "markPlace", map[string]any{"activityId": 817, "placeId": 14}, false)
	call(b, "markPlace", map[string]any{"activityId": 817, "placeId": 18}, true)
	call(a, "appointMinorUser", map[string]any{"activityId": 817, "minorUserId": 0}, false)
	c := connect(account)
	defer c.Close()
	call(c, "getCampUserList", obj, true)
	call(c, "getCampServer", obj, true)
	// A queued 263 job notice must not overwrite the original 814 client's model.
	call(c, "getUserDataForEnterActivity", map[string]any{"activityId": 814}, true)
	ctx.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214181, Data: &gameplay.JoyLifeSkyGovernancePush{Engine: e, World: world, Server: 1, Camp: roles[account].ID%4 + 301}})
	probe := &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	for _, push := range ctx.Drain(probe) {
		if push.OpCode == 214181 {
			t.Fatal("inactive civilization push leaked", push)
		}
	}
	call(c, "getUserDataForEnterActivity", obj, true)
	ctx.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214181, Data: &gameplay.JoyLifeSkyGovernancePush{Engine: e, World: world, Server: 1, Camp: roles[account].ID%4 + 301}})
	found := false
	for _, push := range ctx.Drain(probe) {
		if push.OpCode == 214181 {
			found = true
		}
	}
	if !found {
		t.Fatal("active civilization job push missing")
	}
	if file := os.Getenv("JOY_CIVIL_MARKER_WIRE_OUT"); file != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
