package account

import (
	"bytes"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCharacterCredentialsAndLegacyLogin(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mux := http.NewServeMux()
	New(s, "http://game.test").Register(mux)
	call := func(route, name, password string) int {
		b, _ := json.Marshal(map[string]string{"username": name, "password": password})
		r := httptest.NewRequest("POST", "http://game.test/player/auth/"+route, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	for _, tc := range []struct {
		name, password string
		status         int
	}{
		{"short", "123456", 400}, {"sixacc", "12345", 400}, {"sixacc", "123456", 201},
		{"hanacc", "中文中文中", 400}, {"hanacc", "中文中文中文", 201},
	} {
		if got := call("register", tc.name, tc.password); got != tc.status {
			t.Fatalf("registration %s: got %d want %d", tc.name, got, tc.status)
		}
	}
	if got := call("login", "sixacc", "123456"); got != 200 {
		t.Fatalf("six-character login: %d", got)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("old-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CreateAccount(storage.Account{Username: "old", PasswordHash: string(hash), RoleAccount: "legacy-role"}); err != nil {
		t.Fatal(err)
	}
	if got := call("login", "old", "old-password"); got != 200 {
		t.Fatalf("legacy login: %d", got)
	}
}

func exerciseAuth(t *testing.T, store *storage.Store, reopen func() *storage.Store) {
	t.Helper()
	base := "http://game.test"
	service := New(store, base)
	mux := http.NewServeMux()
	service.Register(mux)
	call := func(path string, body any, cookie *http.Cookie, origin string) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		method := "POST"
		if path == "/player/auth/me" {
			method = "GET"
		}
		r := httptest.NewRequest(method, base+path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	name := fmt.Sprintf("auth_%d", time.Now().UnixNano())
	password := "Synthetic-test-password-482!"
	creds := map[string]string{"username": name, "password": password}
	if w := call("/player/testLogin", map[string]string{"uId": "victim"}, nil, base); w.Code != 401 {
		t.Fatal("anonymous game login accepted")
	}
	if w := call("/player/auth/register", creds, nil, "http://foreign.test"); w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	if w := call("/player/auth/register", creds, nil, base); w.Code != 201 {
		t.Fatalf("register %d %s", w.Code, w.Body.String())
	}
	if w := call("/player/auth/register", creds, nil, base); w.Code != 409 {
		t.Fatal("duplicate registration accepted")
	}
	a, e := store.Account(name)
	if e != nil || a.PasswordHash == password || a.RoleAccount == name {
		t.Fatal("unsafe account storage")
	}
	if w := call("/player/auth/login", map[string]string{"username": name, "password": "incorrect-password"}, nil, base); w.Code != 401 {
		t.Fatal("wrong password accepted")
	}
	w := call("/player/auth/login", creds, nil, base)
	if w.Code != 200 {
		t.Fatalf("login %d", w.Code)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid auth cookie")
	}
	cookie := cookies[0]
	if w := call("/player/auth/me", nil, cookie, base); w.Code != 200 {
		t.Fatal("session missing")
	}
	w = call("/player/testLogin", map[string]string{"uId": "victim"}, cookie, base)
	if w.Code != 200 {
		t.Fatalf("game ticket %d %s", w.Code, w.Body.String())
	}
	var ticket struct {
		PlayerID int64  `json:"playerId"`
		Token    string `json:"token"`
		OpenID   string `json:"openId"`
	}
	if json.Unmarshal(w.Body.Bytes(), &ticket) != nil {
		t.Fatal("ticket JSON")
	}
	if ticket.OpenID != a.RoleAccount || ticket.OpenID == "victim" {
		t.Fatal("client UID replaced authenticated identity")
	}
	if got, ok := service.Validate(ticket.Token, ticket.PlayerID); !ok || got != a.RoleAccount {
		t.Fatal("game ticket rejected")
	}
	if _, ok := service.Validate(ticket.Token, ticket.PlayerID+1); ok {
		t.Fatal("ticket accepted other role")
	}
	// Reopening storage simulates a process restart, including the durable login session.
	other := reopen()
	defer other.Close()
	newService := New(other, base)
	mux = http.NewServeMux()
	newService.Register(mux)
	if w := call("/player/auth/me", nil, cookie, base); w.Code != 200 {
		t.Fatal("session lost after reopen")
	}
	if w := call("/player/auth/login", creds, nil, base); w.Code != 200 {
		t.Fatal("account lost after reopen")
	}
	if w := call("/player/auth/logout", map[string]any{}, cookie, base); w.Code != 200 {
		t.Fatal("logout failed")
	}
	if w := call("/player/auth/me", nil, cookie, base); w.Code != 401 {
		t.Fatal("revoked cookie accepted")
	}
	if _, ok := service.Validate(ticket.Token, ticket.PlayerID); ok {
		t.Fatal("revoked game ticket still valid")
	}
	if w := call("/player/testLogin", nil, cookie, base); w.Code != 401 {
		t.Fatal("revoked session minted ticket")
	}
	t.Log("register, password verification, identity isolation, reopen persistence and logout revocation passed")
}
func TestAuthLifecycle(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		s, e := storage.New(dir)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := open()
	defer s.Close()
	exerciseAuth(t, s, open)
}
func TestAuthMySQLRedis(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("database test disabled")
	}
	open := func() *storage.Store {
		s, e := storage.OpenConfig(file)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := open()
	defer s.Close()
	exerciseAuth(t, s, open)
}
func TestAuthRateLimit(t *testing.T) {
	s := New(nil, "")
	r := httptest.NewRequest("POST", "http://game.test/", nil)
	for i := 0; i < 15; i++ {
		if !s.allowAttempt(r) {
			t.Fatal("early limit")
		}
	}
	if s.allowAttempt(r) {
		t.Fatal("missing rate limit")
	}
}
