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
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestJoyLifeEventWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-event-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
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
	call(a, "missionEnterFloor", map[string]any{"activityId": 814, "missionId": 10001}, true)
	reward := func(c *websocket.Conn, op string, x, y, option int64, want bool) {
		call(c, op, map[string]any{"activityId": 814, "missionId": 10001, "x": x, "y": y, "optionNum": option}, want)
	}
	reward(b, "eventAwardGet", 0, 4, 0, false)
	reward(a, "eventAwardGet", 1, 4, 0, false)
	reward(a, "eventAwardGet", 0, 4, 0, true)
	reward(a, "eventAwardGet", 0, 4, 0, false)
	reward(a, "eventAwardAutoGet", 1, 1, 2, true)
	// Independent test-account power fixture. Rewards, kills, tokens and finish
	// are never seeded: every event is resolved through a real WS request below.
	_, err = store.TransactionMany(initial, func(r map[string]*storage.Role) error {
		var p gameplay.JoyLifePractice
		if er := json.Unmarshal(r[account].Data["joy-life:practice:v1"], &p); er != nil {
			return er
		}
		var highest int64
		for _, row := range cfg.Tables["JoylifeState"] {
			if row.N("activity_type") == 220 && row.N("attributeAdd") > highest {
				highest = row.N("attributeAdd")
				p.StateID = row.N("id")
			}
		}
		p.Forge = &gameplay.JoyLifeForge{Level: 70, Equipped: map[int64]*gameplay.JoyLifeEquipment{}}
		for _, row := range cfg.Tables["JoylifeEquipment"] {
			if row.N("activity_type") == 220 && row.N("quality") == 5 {
				p.Forge.Equipped[row.N("type")] = &gameplay.JoyLifeEquipment{EquipmentID: row.N("id"), BaseLv: 300, AttrAdvanceList: []any{}}
			}
		}
		raw, er := json.Marshal(&p)
		if er == nil {
			r[account].Data["joy-life:practice:v1"] = raw
		}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	var terrain string
	for _, row := range cfg.Tables["JoylifeMission"] {
		if row.N("activity_type") == 220 && row.N("id") == 10001 {
			terrain = fmt.Sprint(row["terrain"])
		}
	}
	for pass := 0; pass < 2; pass++ {
		for _, cell := range strings.Split(terrain, "|") {
			parts := strings.Split(cell, "=")
			coords := strings.Split(parts[0], ",")
			x, _ := strconv.ParseInt(coords[0], 10, 64)
			y, _ := strconv.ParseInt(coords[1], 10, 64)
			id, _ := strconv.ParseInt(parts[1], 10, 64)
			var kind int64
			for _, row := range cfg.Tables["JoylifeMissionEvent"] {
				if row.N("activity_type") == 220 && row.N("id") == id {
					kind = row.N("type")
				}
			}
			if kind == 0 || (x == 0 && y == 4) || (x == 1 && y == 1) {
				continue
			}
			task := kind == 401 || kind == 402
			if task != (pass == 1) {
				continue
			}
			opt := int64(0)
			if kind == 200 {
				opt = 1
			}
			reward(a, "eventAwardGet", x, y, opt, true)
		}
	}
	call(a, "exploreGrid", map[string]any{"activityId": 814, "missionId": 10001, "x": 8, "y": 3}, true)
	call(a, "subsectionGet", map[string]any{"activityId": 814, "missionId": 10001, "subsectionVal": 1}, true)
	c := connect(account)
	defer c.Close()
	call(c, "subsectionGet", map[string]any{"activityId": 814, "missionId": 10001, "subsectionVal": 1}, false)
	call(c, "getUserDataForEnterActivity", obj, true)
	if out := os.Getenv("JOY_EVENT_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
