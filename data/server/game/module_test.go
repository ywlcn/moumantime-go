package game_test

import (
	"bytes"
	"encoding/json"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/account"
	"shiguang/game/modules/user"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) proto.Request {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("..", "testdata", name+".msgpack"))
	if e != nil {
		t.Fatal(e)
	}
	var q proto.Request
	if e = msgpack.Unmarshal(b, &q); e != nil {
		t.Fatal(e)
	}
	if q.Sequence == 0 {
		t.Fatal("lost empty-string sequence key")
	}
	return q
}
func TestClientLoginSettingsPersistenceAndRefusal(t *testing.T) {
	dir := t.TempDir()
	store, e := storage.New(dir)
	if e != nil {
		t.Fatal(e)
	}
	c := &message.Context{Store: store, Initialize: user.Initial, ValidateTicket: func(token string, id int64) (string, bool) {
		return "fixture", token == "fixture-token" && id == 10000000001
	}}
	m := game.New(c)
	s := &message.Session{}
	result, e := m.Registry.Dispatch(s, fixture(t, "user-login"))
	if e != nil {
		t.Fatal(e)
	}
	if result.Response.Code != nil || !s.Authenticated || len(result.Pushes) != 4 || len(result.BeforeResponse) != 7 {
		t.Fatalf("bad login %#v", result)
	}
	for i, code := range []int{218000, 5013001, 20470001, 50050001, 2050001, 501607, 1001} {
		if int(result.BeforeResponse[i].OpCode) != code {
			t.Fatalf("missing prelogin bootstrap %d", code)
		}
	}
	for i, code := range []int{16, 551, 2090001, 612054} {
		if int(result.Pushes[i].OpCode) != code {
			t.Fatalf("missing login bootstrap %d", code)
		}
	}
	b, e := msgpack.Marshal(result.Response)
	if e != nil {
		t.Fatal(e)
	}
	// Exchange artifact is consumed by the recovered JavaScript decoder.
	if e = os.WriteFile(filepath.Join("..", "..", "artifacts", "protocol-response.msgpack"), b, 0600); e != nil {
		t.Fatal(e)
	}
	result, e = m.Registry.Dispatch(s, fixture(t, "settings"))
	if e != nil || result.Response.Code != nil {
		t.Fatalf("settings failed: %v %#v", e, result)
	}
	// A fresh store exercises disk recovery rather than an in-memory cache.
	reopened, e := storage.New(dir)
	if e != nil {
		t.Fatal(e)
	}
	role, e := reopened.Transaction("fixture", func() *storage.Role { t.Fatal("lost role"); return nil }, func(*storage.Role) error { return nil })
	if e != nil || role.Attributes["10056001"] != float64(1) {
		t.Fatalf("settings not durable: %v %#v", e, role)
	}
	if role.Attributes["1007"] != float64(1) || role.Attributes["102007"] != float64(1) {
		t.Fatal("initial age and unlock must survive login and reload")
	}
	bad := proto.Request{Sequence: 5, Module: "role", Operation: "updateDt", Data: []any{int64(10000113005), int64(99999)}}
	result, e = m.Registry.Dispatch(s, bad)
	if e != nil || result.Response.Code == nil {
		t.Fatal("asset write must be refused")
	}
	result, e = m.Registry.Dispatch(s, fixture(t, "unsupported"))
	if e != nil || result.Response.Code == nil || !s.Authenticated {
		t.Fatal("unsupported mutation must not succeed or end session")
	}
	result, e = m.Registry.Dispatch(s, fixture(t, "settings"))
	if e != nil || result.Response.Code != nil {
		t.Fatal("session unusable after refusal")
	}
}
func TestTestLoginUsesLocalTicket(t *testing.T) {
	store, e := storage.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a := account.New(store, "http://127.0.0.1:18880")
	if e = store.CreateAccount(storage.Account{Username: "fixture", RoleAccount: "local-test", PasswordHash: "unused-fixture"}); e != nil {
		t.Fatal(e)
	}
	testSession := strings.Repeat("a", 64)
	if e = store.CreateAuthSession(testSession, "fixture", time.Now().Add(time.Hour).Unix()); e != nil {
		t.Fatal(e)
	}
	mux := http.NewServeMux()
	a.Register(mux)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/player/testLogin", bytes.NewBufferString(`{"uId":"local-test"}`))
	r.AddCookie(&http.Cookie{Name: "sg_session", Value: testSession})
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var data struct {
		PlayerID int64  `json:"playerId"`
		Token    string `json:"token"`
		WS       string `json:"wsAddress"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &data); e != nil {
		t.Fatal(e)
	}
	if account, ok := a.Validate(data.Token, data.PlayerID); !ok || account != "local-test" {
		t.Fatal("ticket mismatch")
	}
	if _, ok := a.Validate(data.Token, data.PlayerID+1); ok {
		t.Fatal("ticket accepted other role")
	}
	if data.WS != "ws://127.0.0.1:18880/ws" {
		t.Fatal(data.WS)
	}
}

func TestServerListSupportsClientLoginConsumer(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	account.New(store, "http://127.0.0.1:18880").Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/server/list", bytes.NewBufferString(`{}`)))
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	// Login.onLoginSuccess calls white.toString() without a null check.
	for _, key := range []string{"white", "audit", "newUser", "quickGame"} {
		if _, ok := result[key].(bool); !ok {
			t.Fatalf("missing boolean %s", key)
		}
	}
	servers := result["serverList"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["serverId"] != result["recommendServerId"] {
		t.Fatal("recommended server is not selectable")
	}
	if result["serverTime"].(float64) < 1e12 {
		t.Fatal("serverTime must be milliseconds")
	}
}
