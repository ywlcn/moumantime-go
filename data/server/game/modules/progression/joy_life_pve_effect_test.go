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

func TestJoyLifeEffectWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-battle-ws-%d", time.Now().UnixNano())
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
	m.registerJoyLifeBattle(reg)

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
	call(a, "exploreGrid", map[string]any{"activityId": 814, "missionId": 10001, "x": 1, "y": 0}, true)
	wires["firstExplore"] = wires["exploreGrid"]
	branch := map[string]any{"activityId": 814, "battleNum": 1, "id": 2}
	call(b, "battleNpcSelect", branch, false)
	call(a, "battleNpcSelect", branch, true)
	call(a, "battleNpcSelect", branch, false)
	call(a, "battleOpenSkill", map[string]any{"activityId": 814, "battleNum": 2}, false)
	call(a, "eventAwardGet", map[string]any{"activityId": 814, "missionId": 10001, "x": 1, "y": 0, "optionNum": 0}, true)
	// Original HP armor/skill-slot fixture; skill charge is generated by actual rounds.
	_, err = store.TransactionMany(initial, func(r map[string]*storage.Role) error {
		var p gameplay.JoyLifePractice
		if er := json.Unmarshal(r[account].Data["joy-life:practice:v1"], &p); er != nil {
			return er
		}
		p.Forge = &gameplay.JoyLifeForge{Level: 1, Equipped: map[int64]*gameplay.JoyLifeEquipment{}}
		for _, row := range cfg.Tables["JoylifeEquipment"] {
			kind := row.N("type")
			if row.N("activity_type") == 220 && row.N("quality") == 1 && (kind == 4 || kind == 12) {
				lv := int64(1)
				if kind == 4 {
					lv = 300
				}
				p.Forge.Equipped[kind] = &gameplay.JoyLifeEquipment{EquipmentID: row.N("id"), BaseLv: lv, AttrAdvanceList: []any{}}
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
	call(a, "exploreGrid", map[string]any{"activityId": 814, "missionId": 10001, "x": 1, "y": 4}, true)
	r, err := store.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	var p gameplay.JoyLifePractice
	if err = json.Unmarshal(r.Data["joy-life:practice:v1"], &p); err != nil {
		t.Fatal(err)
	}
	var at int64
	for i, pt := range p.PVE.Battle.Points {
		if pt.PlayerHP > 0 && pt.Anger >= 100 {
			at = int64(i + 1)
			break
		}
	}
	if at == 0 {
		t.Fatal("no earned charge")
	}
	call(a, "battleOpenSkill", map[string]any{"activityId": 814, "battleNum": at}, true)
	c := connect(account)
	defer c.Close()
	call(c, "battleOpenSkill", map[string]any{"activityId": 814, "battleNum": at, "id": nil}, false)
	call(c, "eventAwardGet", map[string]any{"activityId": 814, "missionId": 10001, "x": 1, "y": 4, "optionNum": 0}, true)
	if out := os.Getenv("JOY_EFFECT_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
