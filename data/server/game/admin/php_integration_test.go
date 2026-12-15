package admin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPHPConsoleHTTP(t *testing.T) {
	php := os.Getenv("SHIGUANG_ADMIN_TEST_PHP")
	if php == "" {
		t.Skip("set SHIGUANG_ADMIN_TEST_PHP for isolated PHP HTTP acceptance")
	}
	cfg, err := gameconfig.Load("../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const id int64 = 881234567
	_, err = s.Transaction("admin-php-http", func() *storage.Role {
		return &storage.Role{ID: id, Account: "admin-php-http", Attributes: map[string]any{"1061": int64(1), "7001": "后台测试角色"}}
	}, func(r *storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(token[:16])
	hashCmd := exec.Command(php, "-r", `echo password_hash(trim(stream_get_contents(STDIN)), PASSWORD_DEFAULT);`)
	hashCmd.Stdin = strings.NewReader(password)
	hash, err := hashCmd.Output()
	if err != nil {
		t.Fatal("PHP password hashing unavailable", err)
	}
	backend := httptest.NewServer(&Handler{Store: s, Engine: &gameplay.Engine{Config: cfg}, Token: hex.EncodeToString(token), ServerID: 1})
	defer backend.Close()
	state := t.TempDir()
	configFile := filepath.Join(state, "admin.json")
	settings, _ := json.Marshal(map[string]any{"username": "test-operator", "passwordHash": string(hash), "apiUrl": backend.URL, "apiToken": hex.EncodeToString(token), "stateDir": state})
	if err = os.WriteFile(configFile, settings, 0600); err != nil {
		t.Fatal(err)
	}
	public, err := filepath.Abs("../../../admin-php/public")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	args := []string{}
	if ext := os.Getenv("SHIGUANG_ADMIN_TEST_PHP_EXT"); ext != "" {
		args = append(args, "-d", "extension_dir="+ext, "-d", "extension=curl")
	}
	args = append(args, "-S", addr, "-t", public)
	cmd := exec.Command(php, args...)
	cmd.Env = append(os.Environ(), "SHIGUANG_ADMIN_CONFIG="+configFile)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	base := "http://" + addr + "/"
	for n := 0; n < 50; n++ {
		resp, e := client.Get(base)
		if e == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fetch := func(values url.Values) string {
		var resp *http.Response
		var e error
		if values == nil {
			resp, e = client.Get(base)
		} else {
			resp, e = client.PostForm(base, values)
		}
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("PHP HTTP status %d", resp.StatusCode)
		}
		return string(b)
	}
	page := fetch(nil)
	csrf := func() string {
		m := regexp.MustCompile(`name="csrf" value="([a-f0-9]+)"`).FindStringSubmatch(page)
		if len(m) != 2 {
			t.Fatal("missing CSRF field")
		}
		return m[1]
	}
	post := func(action string, values url.Values) {
		if values == nil {
			values = url.Values{}
		}
		values.Set("action", action)
		values.Set("csrf", csrf())
		page = fetch(values)
	}
	page = fetch(url.Values{"action": {"login"}, "csrf": {"bad"}, "username": {"test-operator"}, "password": {password}})
	if !strings.Contains(page, "页面已过期") {
		t.Fatal("CSRF bypass")
	}
	post("login", url.Values{"username": {"test-operator"}, "password": {password}})
	if !strings.Contains(page, "玩家服务工作台") {
		t.Fatal("login failed")
	}
	post("lookup", url.Values{"roleId": {strconv.FormatInt(id, 10)}})
	if !strings.Contains(page, "后台测试角色") {
		t.Fatal("role query failed", regexp.MustCompile(`<[^>]+>`).ReplaceAllString(page, ""))
	}
	post("preview", url.Values{"operation": {"voucher"}, "amount": {"100"}, "reason": {"隔离集成验收"}})
	request := regexp.MustCompile(`name="requestId" value="([a-f0-9]+)"`).FindStringSubmatch(page)
	if len(request) != 2 {
		t.Fatal("preview missing")
	}
	post("confirm", url.Values{"requestId": {request[1]}})
	if !strings.Contains(page, "已完成，流水号") {
		t.Fatal("confirmation failed")
	}
	roles, err := s.RolesByAccount([]string{"admin-php-http"})
	if err != nil || gameplay.Get(roles["admin-php-http"], gameplay.Key(13005, 101035)) != 100 {
		t.Fatal("PHP grant not durable", err)
	}
	// Replaying the old confirmation form cannot issue another operation.
	post("confirm", url.Values{"requestId": {request[1]}})
	if !strings.Contains(page, "无匹配的待确认流水") {
		t.Fatal("confirmation replay accepted")
	}
	post("preview", url.Values{"operation": {"mail"}, "title": {"<script>alert(1)</script>"}, "content": {"测试正文"}, "reason": {"邮件预览"}})
	if strings.Contains(page, "<script>alert(1)</script>") || !strings.Contains(page, "&lt;script&gt;") {
		t.Fatal("preview HTML escape failed")
	}
	request = regexp.MustCompile(`name="requestId" value="([a-f0-9]+)"`).FindStringSubmatch(page)
	if len(request) != 2 {
		t.Fatal("mail preview missing")
	}
	post("confirm", url.Values{"requestId": {request[1]}})
	if !strings.Contains(page, "已完成，流水号") {
		t.Fatal("mail confirmation failed")
	}
	post("logout", nil)
	if !strings.Contains(page, "管理员登录") {
		t.Fatal("logout failed")
	}
}
