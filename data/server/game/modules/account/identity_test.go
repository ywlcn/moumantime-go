package account

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestConfiguredServerListTicketLoginAndExistingRole(t *testing.T) {
	identity, err := serveridentity.New(7, 9, []int64{7, 8})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	svc := NewWithIdentity(s, "http://localhost", identity)
	mux := http.NewServeMux()
	svc.Register(mux)
	for _, path := range []string{"/server/list", "/server/getAllServerName"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if path == "/server/list" {
			if body["recommendServerId"] != float64(7) || body["playerServerList"].([]any)[0] != float64(7) || body["serverList"].([]any)[0].(map[string]any)["serverId"] != float64(7) {
				t.Fatal(body)
			}
		} else if body["allServerName"].(map[string]any)["7"] != "7区" || body["allServerName"].(map[string]any)["8"] != "8区" {
			t.Fatal(body)
		}
	}
	if err = s.CreateAccount(storage.Account{Username: "configured", RoleAccount: "configured-role"}); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 64)
	if err = s.CreateAuthSession(token, "configured", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/player/testLogin", strings.NewReader("{}"))
	request.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, request)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var ticket struct {
		ID    int64  `json:"playerId"`
		Token string `json:"token"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &ticket); err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Initialize: func(a string) *storage.Role { return user.InitialWithIdentity(a, identity) }, ValidateTicket: svc.Validate}
	registry := message.NewRegistry()
	(&user.Module{Context: ctx}).RegisterHandlers(registry)
	out, err := registry.Dispatch(&message.Session{}, proto.Request{Sequence: 1, Module: "user", Operation: "login", Data: map[string]any{"playerId": ticket.ID, "token": ticket.Token}})
	if err != nil || out.Response.Code != nil {
		t.Fatal(err, out.Response.Code)
	}
	role, err := s.LoadOrCreate("configured-role", func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(role, 1061) != 7 || role.Attributes["2061"] != "7区" {
		t.Fatal("initial identity not configured")
	}
	// Reopening with different startup defaults must not silently migrate a save.
	s2, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	old, err := s2.LoadOrCreate("configured-role", func() *storage.Role { return user.Initial("configured-role") })
	if err != nil {
		t.Fatal(err)
	}
	if old.ID != ticket.ID || gameplay.Get(old, 1061) != 7 {
		t.Fatal("saved identity reset")
	}
}
