package game_test

import (
	"bytes"
	"fmt"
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
	"shiguang/proto"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
)

func TestMultiWindowThreeWebSocketsIsolationAndReconnect(t *testing.T) {
	var store *storage.Store
	var err error
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	engine := &gameplay.Engine{Config: cfg}
	roles := []*storage.Role{}
	for i := 0; i < 2; i++ {
		account := fmt.Sprintf("multi-window-%d-%d", time.Now().UnixNano(), i)
		role, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			for _, mod := range []int64{3101, 3105, 3110, 3113} {
				r.Set(gameplay.Key(2004, mod), 1)
			}
			r.Set(gameplay.Key(1022, 102006), 1)
			r.Set(gameplay.Key(2022, 102006), 1)
			r.Set(gameplay.Key(13112, 102006), 44000)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, role)
	}
	ctx := &message.Context{Store: store, Initialize: user.Initial, Engine: engine, ValidateTicket: func(token string, id int64) (string, bool) {
		for _, r := range roles {
			if r.ID == id && token == r.Account {
				return r.Account, true
			}
		}
		return "", false
	}}
	server := httptest.NewServer(&gateway.Gateway{Registry: game.New(ctx).Registry})
	defer server.Close()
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
			out := map[string]any{}
			for i := 0; i < n; i++ {
				k, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				v, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				out[fmt.Sprint(k)] = v
			}
			return out, nil
		})
		var value map[string]any
		if err = d.Decode(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	write := func(c *websocket.Conn, v any) {
		t.Helper()
		if q, ok := v.(proto.Request); ok {
			v = map[string]any{"": q.Sequence, "mod": q.Module, "op": q.Operation, "data": q.Data}
		}
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		c.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if err = c.WriteMessage(websocket.BinaryMessage, raw); err != nil {
			t.Fatal(err)
		}
	}
	num := func(v any) int64 { n, _ := message.Integer(v); return n }
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			if num(v[""]) == seq {
				return v
			}
		}
	}
	connect := func(r *storage.Role) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		write(c, proto.Request{Sequence: 1, Module: "user", Operation: "login", Data: map[string]any{"playerId": r.ID, "token": r.Account}})
		if v := response(c, 1); v["code"] != nil {
			t.Fatal("login", v)
		}
		return c
	}
	a, b, other := connect(roles[0]), connect(roles[0]), connect(roles[1])
	defer a.Close()
	defer b.Close()
	defer other.Close()
	request := proto.Request{Sequence: 2, Module: "school", Operation: "giantLvUpOneKey", Data: map[string]any{"tid": int64(102006)}}
	write(a, request)
	write(b, request)
	success := 0
	for _, c := range []*websocket.Conn{a, b} {
		if response(c, 2)["code"] == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("same-account windows upgraded twice", success)
	}
	heartbeat := func(c *websocket.Conn) map[int64]int64 {
		t.Helper()
		write(c, "p")
		for {
			v := read(c)
			if v["t"] != nil {
				dt := map[int64]int64{}
				if a, ok := v["changed"].([]any); ok {
					for i := 0; i+1 < len(a); i += 2 {
						dt[num(a[i])] = num(a[i+1])
					}
				}
				return dt
			}
		}
	}
	for _, c := range []*websocket.Conn{a, b} {
		dt := heartbeat(c)
		if dt[gameplay.Key(9112, 102006)] != 1 || dt[gameplay.Key(13112, 102006)] != 0 {
			t.Fatal("window missed committed state", dt)
		}
	}
	if dt := heartbeat(other); len(dt) != 0 {
		t.Fatal("different account received owner's changes")
	}
	write(other, request)
	if response(other, 2)["code"] != nil {
		t.Fatal("independent account blocked")
	}
	// Closing an older window cannot overwrite progress or unregister a peer.
	a.Close()
	write(b, proto.Request{Sequence: 3, Module: "school", Operation: "giantLvUpOneKey", Data: request.Data})
	if response(b, 3)["code"] == nil {
		t.Fatal("insufficient prestige accepted")
	}
	if dt := heartbeat(b); len(dt) != 0 {
		t.Fatal("business refusal dirtied role")
	}
	rejoined := connect(roles[0])
	defer rejoined.Close()
	for _, role := range roles {
		saved, err := store.LoadOrCreate(role.Account, func() *storage.Role { return user.Initial(role.Account) })
		if err != nil || gameplay.Get(saved, gameplay.Key(9112, 102006)) != 1 || gameplay.Get(saved, gameplay.Key(13112, 102006)) != 0 {
			t.Fatal("reconnect/isolation durable state", err)
		}
	}
	write(rejoined, proto.Request{Sequence: 2, Module: "role", Operation: "updatePower"})
	if response(rejoined, 2)["code"] != nil {
		t.Fatal("reconnected window unusable")
	}
}
