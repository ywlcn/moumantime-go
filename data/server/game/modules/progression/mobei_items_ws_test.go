package progression

import (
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
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestMobeiItemsThreeWebSocketsAndWire(t *testing.T) {
	f := itemsReady(t)
	for _, tid := range []int64{141101, 141102, 141103} {
		itemsStock(t, f, 0, tid, 1)
	}
	build := func(store *storage.Store) *httptest.Server {
		reg := message.NewRegistry()
		m := &Module{Context: &message.Context{Store: store, Engine: f.e, Initialize: user.Initial}}
		m.registerChat(reg)
		m.registerMobeiSignupWorld(reg, f.world, f.unions, f.initU)
		reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
			i, ok := message.Integer(q.Data)
			if !ok || i < 0 || i >= int64(len(f.actors)) {
				return message.Result{}, fmt.Errorf("test actor")
			}
			s.Account = f.actors[i].Account
			s.RoleID = f.actors[i].ID
			s.Authenticated = true
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
		})
		srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
		t.Cleanup(srv.Close)
		return srv
	}
	sa, sb := build(f.a), build(f.b)
	connect := func(srv *httptest.Server) *websocket.Conn {
		ws, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { ws.Close() })
		return ws
	}
	a, b, c := connect(sa), connect(sb), connect(sb)
	raw := []string{}
	send := func(ws *websocket.Conn, seq int64, mod, op string, data any) {
		t.Helper()
		bytes, e := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if e != nil {
			t.Fatal(e)
		}
		if e = ws.WriteMessage(websocket.BinaryMessage, bytes); e != nil {
			t.Fatal(e)
		}
	}
	read := func(ws *websocket.Conn) map[string]any {
		t.Helper()
		ws.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, bytes, e := ws.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		if len(bytes) == 1 && bytes[0] == 'p' {
			return map[string]any{"pong": true}
		}
		var m map[string]any
		if e = msgpack.Unmarshal(bytes, &m); e != nil {
			t.Fatal(e)
		}
		raw = append(raw, base64.StdEncoding.EncodeToString(bytes))
		return m
	}
	response := func(ws *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		r := read(ws)
		if gameplayNumber(r[""]) != seq {
			t.Fatal("unexpected response/push", seq, r)
		}
		return r
	}
	for i, ws := range []*websocket.Conn{a, b, c} {
		send(ws, int64(i+1), "user", "login", int64(i))
		response(ws, int64(i+1))
	}
	for i, ws := range []*websocket.Conn{a, b, c} {
		seq := int64(i + 4)
		send(ws, seq, "chat", "pull", map[string]any{"roomId": "2-"})
		r := response(ws, seq)
		if r["code"] != nil {
			t.Fatal(r)
		}
	}
	send(a, 7, "mobei", "enter", nil)
	response(a, 7)
	for i, tid := range []int64{141101, 141102, 141103} {
		seq := int64(8 + i)
		send(a, seq, "mobei", "useItem", map[string]any{"type": tid})
		if tid != 141103 {
			p := read(a)
			if gameplayNumber(p["opCode"]) != 50350201 {
				t.Fatal("missing authoritative item diff", p)
			}
		}
		r := response(a, seq)
		if r["code"] != nil {
			t.Fatal(r)
		}
	}
	send(a, 11, "mobei", "report", map[string]any{"slotTid": 101})
	r := response(a, 11)
	if r["code"] != nil {
		t.Fatal(r)
	}
	push := read(a)
	if gameplayNumber(push["opCode"]) != 111 {
		t.Fatal("self chat missing", push)
	}
	if e := b.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); e != nil {
		t.Fatal(e)
	}
	read(b)
	push = read(b)
	if gameplayNumber(push["opCode"]) != 111 {
		t.Fatal("same union report missing", push)
	}
	if e := c.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); e != nil {
		t.Fatal(e)
	}
	read(c)
	send(c, 12, "mobei", "getSelfTeam", nil)
	r = response(c, 12)
	if r["code"] != nil {
		t.Fatal(r)
	}
	send(b, 13, "mobei", "enter", nil)
	r = response(b, 13)
	if r["code"] != nil {
		t.Fatal(r)
	}
	payload, _ := json.Marshal(r["data"])
	var view struct {
		Players []gameplay.MobeiPlayer `json:"playerList"`
	}
	json.Unmarshal(payload, &view)
	if len(view.Players) != 1 || view.Players[0].PlayerID != 0 {
		t.Fatal("private reveal leaked to ally", string(payload))
	}
	send(a, 14, "mobei", "report", map[string]any{"slotTid": 101})
	if r = response(a, 14); r["code"] == nil {
		t.Fatal("cooldown absent")
	}
	send(a, 15, "mobei", "useItem", map[string]any{"type": 1})
	if r = response(a, 15); r["code"] == nil {
		t.Fatal("invalid item accepted")
	}
	send(a, 16, "mobei", "getSelfTeam", nil)
	if r = response(a, 16); r["code"] != nil {
		t.Fatal("socket did not survive")
	}
	if dest := os.Getenv("MOBEI_ITEMS_WIRE_OUT"); dest != "" {
		b, e := json.Marshal(raw)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(dest, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
