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

func TestWonderlandDonateWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-donate-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	initial[world] = func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			if r.Account == world {
				continue
			}
			r.Set(gameplay.Key(2004, 6160), true)
			r.Set(1061, 1)
			r.Set(gameplay.Key(13005, 170120), 100)
			r.Set(gameplay.Key(13005, 170123), 6)
			r.Set(gameplay.Key(13005, 101000), 0)
			r.Set(gameplay.Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
		}
		unionFixture := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{777: {ID: 777, Leader: roles[account].ID, Flag: 1, Members: map[int64]gameplay.UnionMember{roles[account].ID: {ID: roles[account].ID, Account: account, Job: 1}, roles[peer].ID: {ID: roles[peer].ID, Account: peer, Job: 0}}}}}
		if roles[world].Data == nil {
			roles[world].Data = map[string]json.RawMessage{}
		}
		roles[world].Data["unions"], _ = json.Marshal(unionFixture)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerWonderlandFoundation(reg, world)
	m.registerActivityRankList(reg, world)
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
	pushes := []map[string]any{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == -3 {
				pushes = append(pushes, v)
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
	wires := map[string]string{}
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		mod := "wonderland"
		if op == "list" {
			mod = "rank"
		}
		if op == "recoverItem" {
			mod = "item"
		}
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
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

	call(a, "donate", map[string]any{"activityId": 819, "propNum": 1}, false)
	call(a, "enterActivity", map[string]any{"activityId": 819}, true)
	call(b, "enterActivity", map[string]any{"activityId": 819}, true)
	call(a, "donate", map[string]any{"activityId": 819, "propNum": 4}, true)
	wires["donate.first"] = wires["donate"]
	call(b, "donate", map[string]any{"activityId": 819, "propNum": 6}, true)
	wires["donate.peer"] = wires["donate"]
	call(a, "donate", map[string]any{"activityId": 819, "propNum": 2}, true)
	wires["donate.final"] = wires["donate"]
	for _, data := range []any{map[string]any{"activityId": 819, "propNum": 1}, map[string]any{"activityId": 818, "propNum": 1}, map[string]any{"activityId": 819, "propNum": 0}, map[string]any{"activityId": 819, "propNum": -1}, map[string]any{"activityId": 819, "propNum": 1.5}, map[string]any{"activityId": 819, "propNum": 101}, map[string]any{"activityId": 819, "propNum": 1, "extra": true}} {
		call(a, "donate", data, false)
		call(a, "getUserData", map[string]any{"activityId": 819}, true)
	}
	// Advance only this test world to two floors, then donate while the peer remains on floor one.
	_, err = store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		if er := wonderClearFloorWS(e, rs[world], rs[account], func() { now = now.Add(time.Second) }); er != nil {
			return er
		}
		rs[account].Set(gameplay.Key(13005, 170123), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call(a, "helpLogReceiveAll", map[string]any{"activityId": 819}, true)
	call(a, "enterFloor", map[string]any{"activityId": 819}, true)
	call(a, "donate", map[string]any{"activityId": 819, "propNum": 1}, true)
	wires["donate.floor2"] = wires["donate"]
	peerView := call(b, "getUserData", map[string]any{"activityId": 819}, true)
	wires["peer.floor1"] = wires["getUserData"]
	ud := peerView["data"].(map[string]any)["userData"].(map[string]any)
	floor, _ := message.Integer(ud["floorId"])
	if floor != 1 {
		t.Fatal("peer moved", ud)
	}
	boat := ud["unionData"].(map[string]any)
	exp, _ := message.Integer(boat["boatExp"])
	if exp != 1300 {
		t.Fatal(boat)
	}
	// Leaving does not reenter a peer via a later donation projection.
	call(b, "leaveActivity", nil, true)
	_, err = store.TransactionMany(initial, func(rs map[string]*storage.Role) error { rs[account].Set(gameplay.Key(13005, 170123), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(a, "donate", map[string]any{"activityId": 819, "propNum": 1}, true)
	call(b, "donate", map[string]any{"activityId": 819, "propNum": 1}, false)
	c := connect(account)
	defer c.Close()
	final := call(c, "getUserData", map[string]any{"activityId": 819}, true)
	wires["reopen"] = wires["getUserData"]
	finalUser := final["data"].(map[string]any)["userData"].(map[string]any)
	got, _ := message.Integer(finalUser["unionData"].(map[string]any)["boatExp"])
	if got != 1400 {
		t.Fatal(finalUser)
	}
	stored, err := store.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(stored, gameplay.Key(13005, 170123)) != 0 || gameplay.Get(stored, gameplay.Key(13005, 101000)) < 11 {
		t.Fatal("donation balance")
	}
	count := 0
	for _, push := range pushes {
		op, _ := message.Integer(push["opCode"])
		if op == 0 {
			op, _ = message.Integer(push["opcode"])
		}
		if op == 28857 {
			raw, _ := msgpack.Marshal(push)
			wires[fmt.Sprintf("push.%d", count)] = base64.StdEncoding.EncodeToString(raw)
			count++
		}
	}
	if count == 0 {
		t.Fatalf("no 28857 push %+v", pushes)
	}
	if out := os.Getenv("WONDER_DONATE_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("two accounts/three WS, donate/flags/refuse/probe/reconnect and %d pushes", count)
}
