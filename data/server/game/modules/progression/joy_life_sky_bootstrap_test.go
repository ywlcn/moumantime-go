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

func TestJoyLifeSkyBootstrapWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-bootstrap-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	testServer := time.Now().UnixMilli()
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(1061, testServer)
			r.Set(gameplay.Key(2004, 5150), true)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerJoyLifePractice(reg)
	m.registerJoyLifePVPEntry(reg, world)
	m.registerJoyLifeEnergy(reg)
	m.registerJoyLifeEquipment(reg)
	m.registerJoyLifePVE(reg)
	m.registerJoyLifeEvents(reg)
	m.registerJoyLifeProfile(reg)
	m.registerActivities(reg)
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
	var handlers sync.WaitGroup
	gw := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer handlers.Wait()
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
		mod := "joyLife"
		action := op
		if parts := strings.SplitN(op, ".", 2); len(parts) == 2 {
			mod = parts[0]
			action = parts[1]
		}
		write(c, map[string]any{"": seq, "mod": mod, "op": action, "data": data})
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
	call(a, "activity.detail", map[string]any{"activityId": 814}, true)
	wires["legacy.detail"] = wires["activity.detail"]
	call(a, "activity.detail", obj, true)
	detailMain := call(a, "activity.detail", obj, true)["data"].(map[string]any)["activity"].(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mainConfig"].(map[string]any)
	if gameconfig.Number(detailMain["serverId"]) != testServer {
		t.Fatal("wire server identity", detailMain)
	}
	call(a, "activity.getConditionRewards", map[string]any{"activityId": 817, "idList": []int64{1}}, false)
	call(a, "getUserDataForEnterActivity", obj, true)
	user := call(b, "getUserDataForEnterActivity", obj, true)["data"].(map[string]any)["userData"].(map[string]any)
	sect, _ := message.Integer(user["sectId"])
	call(a, "startMeditate", obj, true)
	call(a, "getChangeData", obj, true)
	call(a, "getPvpInfo", obj, true)
	call(a, "enterSecondMenu", obj, true)
	wire := fmt.Sprintf("1004-817,%d", sect)
	call(b, "chat.pull", map[string]any{"roomId": wire}, true)
	call(b, "chat.send", map[string]any{"roomId": wire, "content": "独立阵营测试", "contentType": 1}, true)
	pull := call(b, "chat.pull", map[string]any{"roomId": wire}, true)
	if len(pull["data"].(map[string]any)["msgList"].([]any)) != 1 {
		t.Fatal(pull)
	}
	call(b, "chat.pull", map[string]any{"roomId": fmt.Sprintf("1004-817,%d", (sect-300)%4+301)}, false)
	c := connect(peer)
	defer c.Close()
	call(c, "chat.pull", map[string]any{"roomId": wire}, true)
	campPull := wires["chat.pull"]
	call(a, "chat.pull", map[string]any{"roomId": "3-817"}, true)
	wires["activityChat.pull"] = wires["chat.pull"]
	wires["chat.pull"] = campPull
	call(a, "leaveSecondMenu", obj, true)
	activeWires := map[string]string{}
	for k, v := range wires {
		activeWires[k] = v
	}
	main := e.JoyLifeSkyMain(roles[account]).(map[string]any)
	now = time.Unix(gameconfig.Number(main["endTime"])/1000+1, 0)
	display := call(a, "getUserDataForEnterActivity", obj, true)
	wires["display.enter"] = wires["getUserDataForEnterActivity"]
	value := display["data"].(map[string]any)["userData"].(map[string]any)["practiceVal"]
	call(a, "startMeditate", obj, true)
	call(a, "getChangeData", obj, true)
	now = now.Add(time.Hour)
	stable := call(a, "getChangeData", obj, true)["data"].(map[string]any)["changeData"].(map[string]any)["practiceVal"]
	if fmt.Sprint(value) != fmt.Sprint(stable) {
		t.Fatal("display accrued", value, stable)
	}
	wires["display.change"] = wires["getChangeData"]
	for k, v := range activeWires {
		wires[k] = v
	}
	if file := os.Getenv("JOY_SKY_BOOTSTRAP_WIRE_OUT"); file != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
