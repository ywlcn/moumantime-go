package game_test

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
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJoyLifeCivilCounterWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	account := fmt.Sprintf("joy-energy-ws-%d", time.Now().UnixNano())
	actor, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5150), true)
		_, er := engine.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: engine, Initialize: user.Initial, ValidateTicket: func(token string, id int64) (string, bool) { return account, token == account && id == actor.ID }}
	reg := game.New(ctx).Registry
	gw := &gateway.Gateway{Registry: reg}
	var handlers sync.WaitGroup
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer handlers.Wait()
	defer server.Close()
	wire := map[string]string{}
	encode := func(v any) string {
		b, er := msgpack.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		return base64.StdEncoding.EncodeToString(b)
	}
	call := func(c *websocket.Conn, seq int64, mod, op string, data any, want bool) map[string]any {
		t.Helper()
		b, er := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if er != nil {
			t.Fatal(er)
		}
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if er = c.WriteMessage(websocket.BinaryMessage, b); er != nil {
			t.Fatal(er)
		}
		for {
			c.SetReadDeadline(time.Now().Add(30 * time.Second))
			_, b, er = c.ReadMessage()
			if er != nil {
				t.Fatal(er)
			}
			v := map[string]any{}
			d := msgpack.NewDecoder(bytes.NewReader(b))
			d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
				n, er := d.DecodeMapLen()
				if er != nil {
					return nil, er
				}
				out := map[string]any{}
				for i := 0; i < n; i++ {
					k, er := d.DecodeInterface()
					if er != nil {
						return nil, er
					}
					value, er := d.DecodeInterface()
					if er != nil {
						return nil, er
					}
					out[fmt.Sprint(k)] = value
				}
				return out, nil
			})
			if er = d.Decode(&v); er != nil {
				t.Fatal(er)
			}
			n, _ := message.Integer(v[""])
			if n != seq {
				continue
			}
			if (v["code"] == nil) != want {
				t.Fatal(mod, op, v["code"])
			}
			return v
		}
	}
	connect := func() (*websocket.Conn, map[string]any) {
		t.Helper()
		c, _, er := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if er != nil {
			t.Fatal(er)
		}
		return c, call(c, 1, "user", "login", map[string]any{"token": account, "playerId": actor.ID}, true)
	}
	c, login := connect()
	defer c.Close()
	wire["beforeLogin"] = encode(login)

	call(c, 2, "joyLife", "getUserDataForEnterActivity", map[string]any{"activityId": 816}, true)
	call(c, 3, "joyLife", "energyUse", map[string]any{"activityId": 816, "count": 1}, true)
	wire["energyAck"] = encode(call(c, 4, "role", "updateDt", []any{int64(19180), 1}, true))
	call(c, 5, "role", "updateDt", []any{int64(19180), 2}, false)
	draw := call(c, 6, "joyLife", "tripodDraw", map[string]any{"activityId": 816}, true)
	dd := draw["data"].(map[string]any)
	eq := dd["equipment"].(map[string]any)
	id, _ := message.Integer(eq["equipmentId"])
	wire["drawAck"] = encode(call(c, 7, "role", "updateDt", []any{int64(7180), 1}, true))
	call(c, 8, "joyLife", "equipmentReplace", map[string]any{"activityId": 816, "equipmentId": id}, true)
	wire["wornAck"] = encode(call(c, 9, "role", "updateDt", []any{int64(20180), true}, true))
	call(c, 10, "role", "updateDt", []any{int64(7180), 2}, false)
	w, after := connect()
	defer w.Close()
	wire["relogin"] = encode(after)
	wire["entry"] = encode(call(w, 2, "joyLife", "getUserDataForEnterActivity", map[string]any{"activityId": 816}, true))
	stored, er := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if er != nil || gameplay.Get(stored, 19180) != 1 || gameplay.Get(stored, 7180) != 1 || gameplay.Get(stored, 20180) != 1 {
		t.Fatal("reopen counters", er)
	}
	if file := os.Getenv("JOY_CIVIL_COUNTER_WIRE_OUT"); file != "" {
		raw, er := json.Marshal(wire)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
