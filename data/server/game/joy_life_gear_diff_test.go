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

func TestJoyLifeGearDifferenceWebSockets(t *testing.T) {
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
	account := fmt.Sprintf("joy-diff-ws-%d", time.Now().UnixNano())
	actor, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5150), true)
		_, er := engine.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	main := engine.SixCampMain().(map[string]any)
	begin := gameconfig.Number(main["beginTime"])
	ctx := &message.Context{Store: store, Engine: engine, Initialize: user.Initial, ValidateTicket: func(token string, id int64) (string, bool) { return account, token == account && id == actor.ID }}
	reg := game.New(ctx).Registry
	gw := &gateway.Gateway{Registry: reg}
	var handlers sync.WaitGroup
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer server.Close()
	defer handlers.Wait()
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

	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		w, _ := connect()
		defer w.Close()
		windows = append(windows, w)
	}
	var wg sync.WaitGroup
	results := make([]map[string]any, 12)
	for i, w := range windows {
		wg.Add(1)
		go func(i int, w *websocket.Conn) {
			defer wg.Done()
			results[i] = call(w, int64(100+i), "joyLife", "energyUse", map[string]any{"activityId": 814, "count": 1}, true)
		}(i, w)
	}
	wg.Wait()

	for _, v := range results {
		if changed, ok := v["changed"].([]any); ok {
			for i := 0; i < len(changed); i += 2 {
				if fmt.Sprint(changed[i]) == "19180" {
					t.Fatal("energyUse changed count before original +=")
				}
			}
		}
	}
	wire["energyUse"] = encode(results[0])

	drawn := call(c, 182, "joyLife", "tripodDraw", map[string]any{"activityId": 814}, true)
	wire["tripodDraw"] = encode(drawn)
	eq := drawn["data"].(map[string]any)["equipment"].(map[string]any)
	delta := gameconfig.Number(eq["diffPowerVal"])
	if delta <= 0 {
		t.Fatal("missing gear preview power", eq)
	}
	againPending, _ := connect()
	defer againPending.Close()
	persistedPreview, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	var pending map[string]any
	_, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		v, er := engine.JoyLifePracticeCommand(r, "getUserDataForEnterActivity", 814)
		if er == nil {
			pending = v.(map[string]any)["userData"].(map[string]any)
		}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = persistedPreview
	wire["pendingUserData"] = encode(map[string]any{"data": map[string]any{"userData": pending}})
	beforePower := gameconfig.Number(pending["powerVal"])
	replaced := call(c, 186, "joyLife", "equipmentReplace", map[string]any{"activityId": 814, "equipmentId": eq["equipmentId"]}, true)
	wire["equipmentReplace"] = encode(replaced)
	if gameconfig.Number(replaced["data"].(map[string]any)["powerVal"])-beforePower != delta {
		t.Fatal("wire difference disagrees with actual equipped power")
	}
	later, again := connect()
	defer later.Close()
	wire["relogin"] = encode(again)
	wire["detail"] = encode(call(later, 199, "activity", "detail", map[string]any{"activityId": 814}, true))

	persisted, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}

	if gameplay.Get(persisted, gameplay.Key(13005, 155011)) != 18 {
		t.Fatal("energy changed outside actual consumes")
	}
	wire["begin"] = fmt.Sprint(begin)
	wire["now"] = fmt.Sprint(now.Unix())
	if out := os.Getenv("JOY_GEAR_DIFF_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wire)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
