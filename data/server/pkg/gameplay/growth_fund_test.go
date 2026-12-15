package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestGrowthFundDurablePurchaseAndClaim(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 3, 0, 0, 0, time.UTC) }}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	init := func() *storage.Role {
		r := &storage.Role{ID: 20001, Account: "growth-fund", Attributes: map[string]any{}}
		r.Set(Key(2004, 1003), 1)
		r.Set(5001, 10)
		return r
	}
	call := func(op string, args map[string]any) (*storage.Role, error) {
		return s.Transaction("growth-fund", init, func(r *storage.Role) error { _, err := e.GenericActivityCommand(r, 801, op, args); return err })
	}
	_, err = s.Transaction("growth-fund", init, func(r *storage.Role) error { return e.Grant(r, NewAward(), 101000, 100) })
	if err != nil {
		t.Fatal(err)
	}
	r, err := call("buyMall", map[string]any{"mallId": int64(1), "count": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 10 {
		t.Fatal("purchase debit/activation reward mismatch")
	}
	detail, err := e.GenericActivityDetail(r, 801)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(detail)
	if !strings.Contains(string(raw), `"reward":"101000=10;"`) {
		t.Fatal("client activation preview is empty")
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call("buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); !IsRefusal(err) {
		t.Fatal("repeat purchase accepted", err)
	}
	r, err = call("getFundsAward", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Activation 10 + free 5/10 + advanced 30/50, plus two fixed item slots.
	if Get(r, Key(13005, 101000)) != 105 || Get(r, Key(13005, 110065)) != 2 {
		t.Fatal("fund rewards missing")
	}
	before, _ := json.Marshal(r)
	if _, err = call("getFundsAward", nil); !IsRefusal(err) {
		t.Fatal("duplicate claim accepted", err)
	}
	roles, err := s.RolesByAccount([]string{"growth-fund"})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(roles["growth-fund"])
	if string(before) != string(after) {
		t.Fatal("refused claim mutated role")
	}
}
