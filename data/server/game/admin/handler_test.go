package admin

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAdminDurableOperations(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	cfg, err := gameconfig.Load("../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("admin-test-%d", time.Now().UnixNano())
	id := time.Now().UnixNano()%1000000000000 + 1000000
	initial := func() *storage.Role {
		return &storage.Role{ID: id, Account: account, Attributes: map[string]any{"1061": int64(1)}}
	}
	_, err = s.Transaction(account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 125), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Store: s, Engine: e, ServerID: 1, Token: strings.Repeat("x", 40)}
	c := Command{RoleID: id, RequestID: "admin-test-voucher-0001", Operator: "tester", Reason: "isolated acceptance", Operation: "voucher", Amount: 100}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := h.Execute(c); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	read := func() *storage.Role {
		rs, err := s.RolesByAccount([]string{account})
		if err != nil {
			t.Fatal(err)
		}
		return rs[account]
	}
	if got := gameplay.Get(read(), gameplay.Key(13005, 101035)); got != 100 {
		t.Fatalf("duplicate grant %d", got)
	}
	conflict := c
	conflict.Amount = 200
	if _, err = h.Execute(conflict); !gameplay.IsRefusal(err) {
		t.Fatal("payload reuse accepted", err)
	}
	c.Operation = "recharge"
	c.Amount = 0
	c.MallID = 100000000
	c.RequestID = "admin-test-recharge-0001"
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	r := read()
	if gameplay.Get(r, 1015) != 6 || gameplay.Get(r, 9015) != 6 || gameplay.Get(r, gameplay.Key(13005, 101000)) != 120 || gameplay.Get(r, gameplay.Key(13005, 101035)) != 100 {
		t.Fatal("recharge fulfillment mismatch")
	}
	// Retrying an old administrative order after a new process/store is still safe.
	s.Close()
	s = open()
	h.Store = s
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(read(), 1015) != 6 {
		t.Fatal("reopen duplicated recharge")
	}
	bad := c
	bad.RequestID = "admin-test-invalid-0001"
	bad.MallID = 999
	before, _ := json.Marshal(read())
	if _, err = h.Execute(bad); !gameplay.IsRefusal(err) {
		t.Fatal(err)
	}
	after, _ := json.Marshal(read())
	if string(before) != string(after) {
		t.Fatal("failure changed role")
	}
	c = Command{RoleID: id, RequestID: "admin-test-mail-000001", Operator: "tester", Reason: "mail acceptance", Operation: "mail", Title: "维护补偿", Content: "感谢支持", Items: []int64{101000}, Counts: []int64{37}}
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	if _, err = h.Execute(c); err != nil {
		t.Fatal(err)
	}
	list, err := e.MailList(read())
	if err != nil || len(list) != 1 {
		t.Fatal("mail not persisted", err)
	}
	var localized []map[string]string
	if err = json.Unmarshal([]byte(list[0].Content), &localized); err != nil || localized[0]["title"] != "维护补偿" || list[0].TID != 998 {
		t.Fatal("custom mail payload", err)
	}
	if gameplay.Get(read(), gameplay.Key(13005, 101000)) != 120 {
		t.Fatal("unclaimed attachment credited early")
	}
	for i := 0; i < 2; i++ {
		_, err = s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.MailAction(r, "getReward", list[0].UID); return err })
		if i == 0 && err != nil {
			t.Fatal(err)
		}
	}
	if gameplay.Get(read(), gameplay.Key(13005, 101000)) != 157 {
		t.Fatal("mail reward repeated or missing")
	}
	// Granted vouchers are consumable through the existing real recharge path.
	_, err = s.Transaction(account, initial, func(r *storage.Role) error {
		nonce := fmt.Sprintf("%016x%s", e.Sec(), strings.Repeat("a", 32))
		_, err := e.TongBaoRecharge(r, 0, 100000000, nonce, 1)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(read(), gameplay.Key(13005, 101035)) != 94 {
		t.Fatal("voucher not consumable")
	}
	c.RoleID = id + 1
	if _, err = h.Execute(c); !gameplay.IsRefusal(err) {
		t.Fatal("missing role accepted", err)
	}
	h.ServerID = 2
	c.RoleID = id
	if _, err = h.Execute(c); !gameplay.IsRefusal(err) {
		t.Fatal("cross-server grant accepted", err)
	}
	h.ServerID = 1
	for _, tc := range []struct {
		body, token, path string
		status            int
	}{{`{}`, "", "/catalog", 401}, {`{}`, h.Token, "/catalog", 200}, {`{"roleId":1,"unknown":1}`, h.Token, "/role", 400}, {`{} {}`, h.Token, "/catalog", 400}, {`{}`, h.Token, "/missing", 404}} {
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}
