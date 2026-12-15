package game_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
)

func TestHorseTwoWebSocketClients(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var seconds atomic.Int64
	seconds.Store(1792580000)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(seconds.Load(), 0) }}
	accounts := map[int64]string{}
	roles := []*storage.Role{}
	for _, account := range []string{"wire_room_owner", "wire_room_guest"} {
		r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8006), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r)
		accounts[r.ID] = account
	}
	ctx := &message.Context{Engine: e, Store: store, Initialize: user.Initial, ValidateTicket: func(token string, id int64) (string, bool) {
		account, ok := accounts[id]
		return account, ok && token == account
	}}
	server := httptest.NewServer(&gateway.Gateway{Registry: game.New(ctx).Registry})
	defer server.Close()
	clients := []*websocket.Conn{}
	number := func(v any) int64 { n, _ := message.Integer(v); return n }
	read := func(c *websocket.Conn) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		decoder := msgpack.NewDecoder(bytes.NewReader(raw))
		decoder.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
			n, err := d.DecodeMapLen()
			if err != nil {
				return nil, err
			}
			m := map[string]any{}
			for i := 0; i < n; i++ {
				key, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				value, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(key)] = value
			}
			return m, nil
		})
		if err = decoder.Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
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
	seq := int64(0)
	call := func(c *websocket.Conn, mod, op string, data any) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		for {
			v := read(c)
			if number(v[""]) == seq {
				if v["code"] != nil {
					t.Fatalf("%s.%s: %v", mod, op, v["code"])
				}
				return v
			}
		}
	}
	for _, role := range roles {
		c, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		clients = append(clients, c)
		q := fixture(t, "user-login")
		data := q.Data.(map[string]any)
		data["playerId"], data["userId"], data["token"] = role.ID, role.ID, role.Account
		call(c, "user", "login", data)
	}
	owner, guest := clients[0], clients[1]
	created := call(owner, "horseRace", "createRoom", map[string]any{"multi": 1})["data"].(map[string]any)
	call(guest, "horseRace", "joinRoom", map[string]any{"roomId": created["roomId"], "inviter": roles[0].ID, "newPlayer": false, "wechatAvatar": "", "wechatName": ""})
	call(guest, "horseRace", "prepare", map[string]any{"isPrepare": true})
	call(owner, "horseRace", "startRoom", nil)
	var matchID int64
	for {
		v := read(owner)
		if number(v["opCode"]) == 5174101 {
			matchID = number(v["data"].(map[string]any)["matchId"])
			break
		}
	}
	write(guest, "p")
	found := false
	for !found {
		v := read(guest)
		found = number(v["opCode"]) == 5174101
	}
	for round := int64(0); round < 3; round++ {
		args := map[string]any{"matchId": matchID, "roundIndex": round, "horseTypeTid": round + 1}
		call(owner, "horseCommon", "selectHorse", args)
		call(guest, "horseCommon", "selectHorse", args)
		call(owner, "horseCommon", "aiSelectHorse", args)
		call(owner, "horseCommon", "startRound", args)
		seconds.Add(70)
		call(owner, "horseCommon", "endRaceGame", args)
		call(guest, "horseCommon", "endRaceGame", args)
	}
	for i, c := range clients {
		call(c, "horseRace", "enter", nil)
		r, err := store.LoadOrCreate(roles[i].Account, func() *storage.Role { return user.Initial(roles[i].Account) })
		if err != nil || gameplay.Get(r, 14302) != 1 {
			t.Fatal("wire completion not durable", err)
		}
	}
	t.Log(fmt.Sprintf("two authenticated sockets completed shared match %d", matchID))
}
