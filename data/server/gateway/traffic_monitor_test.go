package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/proto"
)

func TestGatewayMonitorRealWebSocket(t *testing.T) {
	var b bytes.Buffer
	m := NewTrafficMonitor(log.New(&b, "", 0))
	m.now = func() time.Time { return time.Unix(10000, 0) }
	registry := message.NewRegistry()
	registry.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Authenticated = true
		s.Account = "actor"
		s.RoleID = 123
		return message.Result{Response: proto.Response{Sequence: q.Sequence}}, nil
	})
	registry.Register("activity", "claim", func(s *message.Session, q proto.Request) (message.Result, error) {
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"success": false, "reason": "test refusal"}}}, nil
	})
	registry.Register("rank", "list", func(s *message.Session, q proto.Request) (message.Result, error) {
		return message.Result{Response: proto.Response{Sequence: q.Sequence}}, nil
	})
	server := httptest.NewServer(&Gateway{Registry: registry, Monitor: m, ClientIdentity: func(*http.Request) (string, string) { return "testuser", "actor" }})
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), http.Header{"Origin": []string{server.URL}, "X-Real-IP": []string{"203.0.113.11"}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for i := 0; i < 25; i++ {
		mod, op := "activity", "claim"
		if i == 0 {
			mod, op = "user", "login"
		}
		if i > 12 {
			mod, op = "rank", "list"
		}
		payload, _ := msgpack.Marshal(map[string]any{"": int64(i + 1), "mod": mod, "op": op, "data": nil})
		if err = conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, _, err = conn.ReadMessage(); err != nil {
			t.Fatal(err)
		}
	}
	if err = conn.WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = conn.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	deadline := time.Now().Add(time.Second)
	for {
		m.mu.Lock()
		online := m.online
		m.mu.Unlock()
		if online == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("connection count leaked")
		}
		time.Sleep(time.Millisecond)
	}
	m.flush(time.Now())
	records := monitorRecords(t, &b)
	if len(records) != 3 {
		t.Fatal(records)
	}
	if records[0]["event"] != "repeated_failure" || records[0]["account"] != "testuser" || records[0]["ip"] != "203.0.113.11" {
		t.Fatal(records)
	}
	last := records[2]
	if last["requests"] != float64(25) || last["heartbeats"] != float64(1) || last["failed_requests"] != float64(12) || last["warned_accounts"] != float64(1) {
		t.Fatal(last)
	}
}

func monitorRecords(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		if line == "" {
			continue
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "gateway_monitor ")), &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}
func TestTrafficRateHeartbeatCooldownAndSummary(t *testing.T) {
	var b bytes.Buffer
	m := NewTrafficMonitor(log.New(&b, "", 0))
	now := time.Unix(1000, 0)
	m.now = func() time.Time { return now }
	c := m.connect(&message.Session{Account: "role-account", RoleID: 42}, "203.0.113.5", "tester", "role-account")
	for i := 0; i < 100; i++ {
		c.request("heartbeat", true)
	}
	for i := 0; i < 20; i++ {
		c.request("rank.list", false)
	}
	if b.Len() != 0 {
		t.Fatal("warned at <=20 or on heartbeats")
	}
	c.request("grade.rank", false)
	records := monitorRecords(t, &b)
	if len(records) != 1 || records[0]["requests"] != float64(21) || records[0]["account"] != "tester" || records[0]["heartbeats"] != float64(100) {
		t.Fatal(records)
	}
	now = now.Add(time.Second)
	for i := 0; i < 30; i++ {
		c.request("rank.list", false)
	}
	if len(monitorRecords(t, &b)) != 1 {
		t.Fatal("cooldown failed")
	}
	now = now.Add(59 * time.Second)
	for i := 0; i < 21; i++ {
		c.request("rank.list", false)
	}
	if len(monitorRecords(t, &b)) != 2 {
		t.Fatal("warning not rearmed")
	}
	c.close()
	m.flush(now)
	records = monitorRecords(t, &b)
	last := records[len(records)-1]
	if last["online_connections"] != float64(0) || last["requests"] != float64(72) || last["total_requests"] != float64(172) || last["warned_accounts"] != float64(1) {
		t.Fatal(last)
	}
	m.flush(now.Add(time.Minute))
	last = monitorRecords(t, &b)[3]
	if last["requests"] != float64(0) || last["warned_accounts"] != float64(0) {
		t.Fatal("minute reset", last)
	}
}
func TestFailureStreakIndependentProtocolsConnectionsAndReset(t *testing.T) {
	var b bytes.Buffer
	m := NewTrafficMonitor(log.New(&b, "", 0))
	c := m.connect(&message.Session{Account: "a", RoleID: 1}, "127.0.0.1", "", "")
	defer c.close()
	for i := 0; i < 10; i++ {
		c.outcome("activity.claim", "insufficient", false)
		c.outcome("grade.rank", "", false)
	}
	if b.Len() != 0 {
		t.Fatal("warned at 10")
	}
	c.outcome("activity.claim", "insufficient", false)
	for i := 0; i < 30; i++ {
		c.outcome("activity.claim", "insufficient", false)
	}
	if len(monitorRecords(t, &b)) != 1 {
		t.Fatal("failure warning flooded")
	}
	other := m.connect(&message.Session{Account: "a", RoleID: 1}, "127.0.0.1", "", "")
	other.outcome("activity.claim", "insufficient", false)
	other.close()
	if len(monitorRecords(t, &b)) != 1 {
		t.Fatal("connections shared streak")
	}
	c.outcome("activity.claim", "", false)
	for i := 0; i < 11; i++ {
		c.outcome("activity.claim", "insufficient", false)
	}
	records := monitorRecords(t, &b)
	if len(records) != 2 || records[1]["count"] != float64(11) {
		t.Fatal(records)
	}
	m.flush(time.Now())
	last := monitorRecords(t, &b)[2]
	if last["warned_accounts"] != float64(1) {
		t.Fatal(last)
	}
}
func TestResponseFailuresAndTrustedProxy(t *testing.T) {
	for _, tc := range []struct {
		response proto.Response
		err      error
		failed   bool
	}{
		{proto.Response{}, nil, false}, {proto.Refuse(1, "bad"), nil, true}, {proto.Response{}, errors.New("storage unavailable"), true},
		{proto.Response{Data: map[string]any{"success": false, "reason": "not ready"}}, nil, true},
		{proto.Response{Data: map[string]any{"success": true}}, nil, false}, {proto.Response{Data: struct{ Success bool }{false}}, nil, true},
	} {
		if (responseFailure(tc.response, tc.err) != "") != tc.failed {
			t.Fatal(tc)
		}
	}
	r := httptest.NewRequest("GET", "http://game/ws", nil)
	r.RemoteAddr = "127.0.0.1:80"
	r.Header.Set("X-Real-IP", "203.0.113.8")
	if clientIP(r) != "203.0.113.8" {
		t.Fatal(clientIP(r))
	}
	r.RemoteAddr = "198.51.100.1:55"
	if clientIP(r) != "198.51.100.1" {
		t.Fatal("spoofed IP accepted")
	}
	r.RemoteAddr = "[::1]:80"
	r.Header.Set("X-Real-IP", "garbage")
	if clientIP(r) != "::1" {
		t.Fatal("invalid proxy address")
	}
}
func TestMonitorConcurrencyAndCancellation(t *testing.T) {
	var b bytes.Buffer
	m := NewTrafficMonitor(log.New(&b, "", 0))
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := m.connect(&message.Session{Account: "test"}, "127.0.0.1", "", "")
			defer c.close()
			for j := 0; j < 100; j++ {
				c.request("rank.list", false)
				c.outcome("rank.list", "", false)
			}
		}()
	}
	wg.Wait()
	m.flush(time.Now())
	records := monitorRecords(t, &b)
	last := records[len(records)-1]
	if last["requests"] != float64(1200) || last["online_connections"] != float64(0) {
		t.Fatal(last)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ticker leaked")
	}
}

func TestMonitorTopLimitsAndBoundedUnknownProtocols(t *testing.T) {
	counts := map[string]uint64{}
	for i := 0; i < maxMonitorRoutes+20; i++ {
		key := fmt.Sprintf("route.%04d", i)
		counts[countKey(counts, key)]++
	}
	if len(counts) != maxMonitorRoutes+1 || counts["<other>"] != 20 {
		t.Fatal("unbounded protocol cardinality")
	}
	if got := top(counts, 10); len(got) != 10 || got[0].Protocol != "<other>" || got[1].Protocol != "route.0000" {
		t.Fatal("top order/limit", got)
	}
	if len(top(counts, 3)) != 3 {
		t.Fatal("rate top3 limit")
	}
}
