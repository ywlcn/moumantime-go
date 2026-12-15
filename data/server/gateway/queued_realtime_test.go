package gateway

import (
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"shiguang/game/message"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestGatewayDrainsCommittedNotificationsWithoutHeartbeat(t *testing.T) {
	c := &message.Context{}
	r := message.NewRegistry()
	r.DrainPushes = c.Drain
	r.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = "queued-realtime"
		s.RoleID = 1
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence}}, nil
	})
	server := httptest.NewServer(&Gateway{Registry: r})
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), http.Header{"Origin": []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	b, _ := msgpack.Marshal(map[string]any{"": 1, "mod": "user", "op": "login"})
	if err = conn.WriteMessage(websocket.BinaryMessage, b); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	if _, _, err = conn.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	c.Enqueue("queued-realtime", proto.Push{Sequence: -3, OpCode: 601552, Data: map[string]any{"type": 1, "playerId": 1}})
	_, b, err = conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	var push proto.Push
	if err = msgpack.Unmarshal(b, &push); err != nil || push.OpCode != 601552 {
		t.Fatal("idle queue was not delivered", push, err)
	}
}
