package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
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

func TestGatewayRealtimeCommittedMailSilentConnection(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var er error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, er = storage.OpenConfig(config)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	reader, writer := open(), open()
	defer reader.Close()
	defer writer.Close()
	account := fmt.Sprintf("mail-silent-ws-%d", time.Now().UnixNano())
	id := time.Now().UnixMilli() * 100
	initial := func() *storage.Role {
		return &storage.Role{ID: id, Account: account, Attributes: map[string]any{fmt.Sprint(gameplay.Key(2004, 125)): int64(1)}}
	}
	engine := &gameplay.Engine{Config: cfg}
	ctx := &message.Context{Store: reader, Engine: engine, Initialize: func(string) *storage.Role { return initial() }}
	registry := message.NewRegistry()
	registry.PollRealtime = ctx.PollRealtime
	registry.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		role, er := reader.LoadOrCreate(account, initial)
		if er != nil {
			return message.Result{}, er
		}
		list, er := engine.MailList(role)
		if er != nil {
			return message.Result{}, er
		}
		s.Authenticated, s.Account, s.RoleID = true, account, id
		return message.Result{Response: proto.Response{Sequence: q.Sequence}, Pushes: []proto.Push{{Sequence: -3, OpCode: 551, Data: map[string]any{"mailList": list}}}}, nil
	})
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		(&Gateway{Registry: registry}).ServeHTTP(w, r)
	}))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), http.Header{"Origin": []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	login, _ := msgpack.Marshal(map[string]any{"": 1, "mod": "user", "op": "login"})
	if err = conn.WriteMessage(websocket.BinaryMessage, login); err != nil {
		t.Fatal(err)
	}
	readFrame := func() []byte {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, b, er := conn.ReadMessage()
		if er != nil {
			t.Fatal(er)
		}
		return b
	}
	readMail := func(opcode int, count int) []*gameplay.Mail {
		t.Helper()
		var frame struct {
			OpCode int `msgpack:"opCode"`
			Data   struct {
				MailList []*gameplay.Mail `msgpack:"mailList"`
			} `msgpack:"data"`
		}
		if er := msgpack.Unmarshal(readFrame(), &frame); er != nil {
			t.Fatal(er)
		}
		if frame.OpCode != opcode || len(frame.Data.MailList) != count {
			t.Fatalf("mail frame opcode=%d count=%d, expected %d/%d", frame.OpCode, len(frame.Data.MailList), opcode, count)
		}
		return frame.Data.MailList
	}
	readFrame() // Login response; no request or heartbeat is sent after this.
	readMail(551, 0)
	var uid int64
	_, err = writer.Transaction(account, initial, func(r *storage.Role) error {
		var er error
		uid, er = engine.DeliverMail(r, "silent-external-delivery", 2, "", &gameplay.Award{IDs: []int64{101000}, Counts: []int64{7}})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	mail := readMail(552, 1)[0]
	if mail.UID != uid || mail.Read || mail.Rewarded || mail.Annexes == nil || mail.Annexes.Counts[0] != 7 {
		t.Fatalf("unexpected new mail: %+v", mail)
	}
	_, err = writer.Transaction(account, initial, func(r *storage.Role) error {
		_, er := engine.MailAction(r, "getReward", uid)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	mail = readMail(552, 1)[0]
	if mail.UID != uid || !mail.Read || !mail.Rewarded {
		t.Fatalf("claim state not refreshed: %+v", mail)
	}
	role, err := reader.LoadOrCreate(account, initial)
	if err != nil || gameplay.Get(role, gameplay.Key(13005, 101000)) != 7 {
		t.Fatal("attachment grant was not durable", err)
	}
	_, err = writer.Transaction(account, initial, func(r *storage.Role) error {
		_, er := engine.MailAction(r, "delete", uid)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	readMail(551, 0)
	conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("silent mail connection did not exit")
	}
}

func TestGatewayRealtimeMailWithoutHeartbeatAndSerializedResponses(t *testing.T) {
	registry := message.NewRegistry()
	pending := false // Owned by the gateway event loop, including both callbacks.
	registry.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Authenticated, s.Account, s.RoleID = true, "mail-reader", 123
		pending = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence}, Pushes: []proto.Push{{Sequence: -3, OpCode: 551}}}, nil
	})
	registry.PollRealtime = func(s *message.Session) ([]proto.Push, error) {
		if !s.Authenticated || s.Account != "mail-reader" || s.RoleID != 123 {
			return nil, errors.New("unexpected realtime identity")
		}
		if !pending {
			return nil, nil
		}
		pending = false
		return []proto.Push{{Sequence: -3, OpCode: 552, Data: map[string]any{"source": "timer"}}}, nil
	}
	registry.Register("test", "ordered", func(_ *message.Session, q proto.Request) (message.Result, error) {
		pending = true
		// A tick becomes due while Dispatch runs. It must wait for the entire
		// response sequence rather than racing the handler or its socket writes.
		time.Sleep(1100 * time.Millisecond)
		return message.Result{BeforeResponse: []proto.Push{{Sequence: -3, OpCode: 9001}}, Response: proto.Response{Sequence: q.Sequence}, Pushes: []proto.Push{{Sequence: -3, OpCode: 9002}}}, nil
	})
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		(&Gateway{Registry: registry}).ServeHTTP(w, r)
	}))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), http.Header{"Origin": []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send := func(seq int64, mod, op string) {
		t.Helper()
		b, er := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op})
		if er != nil {
			t.Fatal(er)
		}
		if er = conn.WriteMessage(websocket.BinaryMessage, b); er != nil {
			t.Fatal(er)
		}
	}
	receive := func(key string, expected int64) {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, b, er := conn.ReadMessage()
		if er != nil {
			t.Fatal(er)
		}
		var frame map[string]any
		if er = msgpack.Unmarshal(b, &frame); er != nil {
			t.Fatal(er)
		}
		got, _ := message.Integer(frame[key])
		if got != expected {
			t.Fatalf("expected %s=%d, got %v", key, expected, frame)
		}
	}
	send(1, "user", "login")
	receive("", 1)
	receive("opCode", 551)
	// No heartbeat or other request: the timer must deliver this frame itself.
	receive("opCode", 552)
	send(2, "test", "ordered")
	receive("opCode", 9001)
	receive("", 2)
	receive("opCode", 9002)
	receive("opCode", 552)
	conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("gateway/reader did not stop after disconnect")
	}
}

func TestGatewayRealtimeFailureStopsBlockedReader(t *testing.T) {
	registry := message.NewRegistry()
	registry.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence}}, nil
	})
	registry.PollRealtime = func(*message.Session) ([]proto.Push, error) {
		return nil, errors.New("test persistence unavailable")
	}
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		(&Gateway{Registry: registry}).ServeHTTP(w, r)
	}))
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
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("realtime storage failure did not close the connection")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked websocket reader leaked on realtime failure")
	}
}
