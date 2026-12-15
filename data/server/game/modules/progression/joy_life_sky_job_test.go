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

func TestJoyLifeSkyJobWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-sky-job-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(1061, 1)
			if r.Account == peer {
				r.ID = roles[account].ID + 4
			}
			r.Set(gameplay.Key(2004, 5150), true)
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
	// Client closes below run first; wait for hijacked handlers before the store
	// and TempDir are closed, including any final PollChanges writes.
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
	camp := roles[account].ID%4 + 301
	query := map[string]any{"activityId": 817, "campId": camp}
	call(a, "getMajorUser", query, true)
	first := call(a, "enterSectMount", obj, true)["data"].(map[string]any)["oldMountInfo"].(map[string]any)
	write(a, "p")
	for {
		v := read(a)
		opcode, _ := message.Integer(v["opCode"])
		if opcode != 214193 {
			continue
		}
		data := v["data"].(map[string]any)
		info := data["newMountInfo"].(map[string]any)
		if gameconfig.Number(info["mountId"]) != gameconfig.Number(first["mountId"]) {
			t.Fatal("stale mount push", v)
		}
		raw, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		wires["mountPush"] = base64.StdEncoding.EncodeToString(raw)
		break
	}
	call(b, "enterSectMount", obj, true)
	call(a, "getMountInfo", query, true)
	call(a, "getMajorUser", query, true)
	visit := map[string]any{"activityId": 817, "mountId": first["mountId"], "roomId": first["roomId"]}
	call(b, "enterOtherSectMount", visit, true)
	call(a, "enterOtherSectMount", map[string]any{"activityId": 817, "mountId": first["mountId"], "roomId": 999999}, false)
	// Twelve actual simultaneous connections enter an existing membership without duplication.
	peers := make([]*websocket.Conn, 12)
	for i := range peers {
		peers[i] = connect(account)
		defer peers[i].Close()
	}
	for _, c := range peers {
		write(c, map[string]any{"": int64(100), "mod": "joyLife", "op": "enterSectMount", "data": obj})
	}
	for _, c := range peers {
		v := response(c, 100)
		if v["code"] != nil {
			t.Fatal(v)
		}
	}
	own := call(b, "enterSectMount", obj, true)["data"].(map[string]any)["oldMountInfo"].(map[string]any)
	call(b, "leaveSectMount", map[string]any{"activityId": 817, "mountId": own["mountId"], "roomId": own["roomId"]}, true)
	call(b, "leaveSectMount", map[string]any{"activityId": 817, "mountId": own["mountId"], "roomId": own["roomId"]}, false)
	c := connect(account)
	defer c.Close()
	call(c, "enterSectMount", obj, true)
	call(c, "getMajorUser", query, true)
	// A queued 263 job notice must not overwrite the original 814 client's model.
	call(c, "getUserDataForEnterActivity", map[string]any{"activityId": 814}, true)
	ctx.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeCivilMountPush{Engine: e, World: world, Server: 1, Player: roles[account].ID, ActivityID: 817}})
	probe := &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	for _, push := range ctx.Drain(probe) {
		if push.OpCode == 214193 {
			t.Fatal("inactive civilization push leaked", push)
		}
	}
	call(c, "getUserDataForEnterActivity", map[string]any{"activityId": 816}, true)
	ctx.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeCivilMountPush{Engine: e, World: world, Server: 1, Player: roles[account].ID, ActivityID: 817}})
	for _, push := range ctx.Drain(probe) {
		if push.OpCode == 214193 {
			t.Fatal("274 push entered 263")
		}
	}
	call(c, "getUserDataForEnterActivity", obj, true)
	ctx.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeCivilMountPush{Engine: e, World: world, Server: 1, Player: roles[account].ID, ActivityID: 817}})
	found := false
	for _, push := range ctx.Drain(probe) {
		if push.OpCode == 214193 {
			found = true
		}
	}
	if !found {
		t.Fatal("active civilization job push missing")
	}
	if file := os.Getenv("JOY_CIVIL_JOB_WIRE_OUT"); file != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
