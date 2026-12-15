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

func TestRuneAndActivityBootstrapArriveBeforeLoginPromiseCompletes(t *testing.T) {
	registry := message.NewRegistry()
	registry.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"dt": []any{}}}, BeforeResponse: []proto.Push{{Sequence: -3, OpCode: 20470001, Data: map[string]any{"boxes": []any{}, "stones": []any{}, "maxStoneId": 0}}, {Sequence: -3, OpCode: 1001, Data: map[string]any{"mainConfig": []any{}}}}}, nil
	})
	registry.Register("rune", "lockStone", func(_ *message.Session, q proto.Request) (message.Result, error) {
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: true}, Pushes: []proto.Push{{Sequence: -3, OpCode: 20470001, Data: map[string]any{"boxes": []any{}, "stones": []any{}}}}}, nil
	})
	server := httptest.NewServer(&Gateway{Registry: registry})
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), http.Header{"Origin": []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send := func(sequence int64, module, op string) {
		t.Helper()
		b, err := msgpack.Marshal(map[string]any{"": sequence, "mod": module, "op": op, "data": nil})
		if err != nil {
			t.Fatal(err)
		}
		if err = conn.WriteMessage(websocket.BinaryMessage, b); err != nil {
			t.Fatal(err)
		}
	}
	receive := func() map[string]any {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, b, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var frame map[string]any
		if err = msgpack.Unmarshal(b, &frame); err != nil {
			t.Fatal(err)
		}
		return frame
	}
	number := func(frame map[string]any, key string) int64 { n, _ := message.Integer(frame[key]); return n }
	send(41, "user", "login")
	first, second, third := receive(), receive(), receive()
	if number(first, "opCode") != 20470001 || number(second, "opCode") != 1001 || number(third, "") != 41 {
		t.Fatalf("native rune initializer ran without data: %v / %v / %v", first, second, third)
	}
	send(42, "rune", "lockStone")
	first, second = receive(), receive()
	if number(first, "") != 42 || number(second, "opCode") != 20470001 {
		t.Fatal("ordinary request callbacks must still run before post-action snapshots")
	}
}
