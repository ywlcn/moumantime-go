package game_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
)

// Explicit opt-in: this exercises the configured service (loopback by default)
// and creates a unique test account. Normal unit tests never dial it.
func TestLiveLocalLogin(t *testing.T) {
	if os.Getenv("SHIGUANG_LIVE_TEST") != "1" {
		t.Skip("local service test not enabled")
	}
	origin := os.Getenv("SHIGUANG_LIVE_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:18880"
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 10 * time.Second, Jar: jar}
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	credentials, _ := json.Marshal(map[string]string{"username": fmt.Sprintf("live_%d", time.Now().UnixNano()), "password": hex.EncodeToString(secret)})
	for _, route := range []string{"register", "login"} {
		res, err := client.Post(origin+"/player/auth/"+route, "application/json", bytes.NewReader(credentials))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 && res.StatusCode != 201 {
			t.Fatalf("auth %s status %d", route, res.StatusCode)
		}
	}
	response, err := client.Post(origin+"/player/testLogin", "application/json", bytes.NewBufferString(`{"uId":"protocol-smoke-test"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("HTTP login status %d", response.StatusCode)
	}
	var ticket struct {
		PlayerID int64  `json:"playerId"`
		Token    string `json:"token"`
		WS       string `json:"wsAddress"`
	}
	if err := json.NewDecoder(response.Body).Decode(&ticket); err != nil {
		t.Fatal(err)
	}
	if ticket.WS != strings.Replace(origin, "http", "ws", 1)+"/ws" {
		t.Fatal("unexpected socket destination")
	}
	conn, _, err := websocket.DefaultDialer.Dial(ticket.WS, http.Header{"Origin": []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	read := func() ([]byte, map[string]any) {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		kind, body, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if kind != websocket.BinaryMessage {
			t.Fatal("expected binary response")
		}
		var result map[string]any
		if err := msgpack.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
		return body, result
	}
	write := func(value any) {
		t.Helper()
		body, err := msgpack.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteMessage(websocket.BinaryMessage, body); err != nil {
			t.Fatal(err)
		}
	}
	q := fixture(t, "user-login")
	data := q.Data.(map[string]any)
	data["playerId"], data["userId"], data["token"] = ticket.PlayerID, ticket.PlayerID, ticket.Token
	write(map[string]any{"": q.Sequence, "mod": q.Module, "op": q.Operation, "data": data})
	body, reply := read()
	if reply["code"] != nil {
		t.Fatal("login refused")
	}
	loginData, ok := reply["data"].(map[string]any)
	if !ok {
		t.Fatal("missing login data")
	}
	dt, ok := loginData["dt"].([]any)
	if !ok || len(dt) == 0 || len(dt)%2 != 0 {
		t.Fatal("invalid initial attributes")
	}
	if err := os.WriteFile(filepath.Join("..", "..", "artifacts", "protocol-response.msgpack"), body, 0600); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []int64{16, 1001} {
		_, push := read()
		n := func(v any) int64 {
			switch x := v.(type) {
			case int8:
				return int64(x)
			case int16:
				return int64(x)
			case int32:
				return int64(x)
			case int64:
				return x
			case uint8:
				return int64(x)
			case uint16:
				return int64(x)
			}
			return 0
		}
		if n(push[""]) != -3 || n(push["opCode"]) != expected {
			t.Fatal("unexpected initial push")
		}
	}
	write("p")
	_, pong := read()
	if pong["t"] == nil {
		t.Fatal("missing heartbeat time")
	}
	if err := conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	t.Log("HTTP ticket, WebSocket authentication, initial attributes, two pushes, heartbeat: PASS")
}
