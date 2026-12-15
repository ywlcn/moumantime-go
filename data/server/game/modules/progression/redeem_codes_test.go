package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRedeemCodesConcurrentGlobalLimitRollbackAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	now := time.Now().Unix()
	one := fmt.Sprintf("single-%d", stamp)
	rollback := fmt.Sprintf("rollback-%d", stamp)
	rules := []gameplay.RedeemCode{{Code: one, Begin: now - 1, End: now + 100, MaxUses: 1, Rewards: []gameplay.RedeemReward{{ID: 101000, Count: 5}}}, {Code: rollback, MaxUses: 1, Rewards: []gameplay.RedeemReward{{ID: 101000, Count: 7}, {ID: 110065, Count: 1}}}}
	path := filepath.Join(t.TempDir(), "codes.json")
	raw, _ := json.Marshal(rules)
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := gameplay.LoadRedeemCodes(path)
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, RedeemCodes: loaded, Now: func() time.Time { return time.Unix(now, 0) }}
	registry := func(s *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		(&Module{Context: &message.Context{Store: s, Initialize: user.Initial, Engine: e}}).registerRedeemCodes(reg)
		return reg
	}
	ra, rb := registry(a), registry(b)
	sessions := []*message.Session{}
	for i := 0; i < 8; i++ {
		account := fmt.Sprintf("redeem-test-%d-%d", stamp, i)
		r, err := a.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	call := func(reg *message.Registry, s *message.Session, data any) (message.Result, error) {
		return reg.Dispatch(s, proto.Request{Sequence: 13, Module: "cdkey", Operation: "exchange", Data: data})
	}
	for _, bad := range []any{nil, map[string]any{"codeStr": 123}, map[string]any{"codeStr": one, "award": 999}, map[string]any{"codeStr": "unknown"}} {
		out, err := call(ra, sessions[0], bad)
		if err != nil || out.Response.Code == nil {
			t.Fatal("invalid code accepted", out, err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for i, s := range sessions {
		wg.Add(1)
		go func(i int, s *message.Session) {
			defer wg.Done()
			reg := ra
			if i%2 != 0 {
				reg = rb
			}
			out, err := call(reg, s, map[string]any{"codeStr": one})
			if err != nil {
				t.Error(err)
			}
			results <- err == nil && out.Response.Code == nil
		}(i, s)
	}
	wg.Wait()
	close(results)
	success := 0
	for ok := range results {
		if ok {
			success++
		}
	}
	if success != 1 {
		t.Fatal("global code used more than once", success)
	}
	var total int64
	for _, s := range sessions {
		r, err := a.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
		if err != nil {
			t.Fatal(err)
		}
		total += gameplay.Get(r, gameplay.Key(13005, 101000))
	}
	if total != 5 {
		t.Fatal("duplicate global award", total)
	}
	s := sessions[0]
	initial := func() *storage.Role { return user.Initial(s.Account) }
	_, err = a.Transaction(s.Account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110065), int64(9007199254740991)); return nil })
	if err != nil {
		t.Fatal(err)
	}
	before, err := a.LoadOrCreate(s.Account, initial)
	if err != nil {
		t.Fatal(err)
	}
	out, err := call(ra, s, map[string]any{"codeStr": rollback})
	if err != nil || out.Response.Code == nil {
		t.Fatal("overflow accepted", err)
	}
	after, _ := a.LoadOrCreate(s.Account, initial)
	if gameplay.Get(before, gameplay.Key(13005, 101000)) != gameplay.Get(after, gameplay.Key(13005, 101000)) {
		t.Fatal("first reward escaped rollback")
	}
	_, err = a.Transaction(s.Account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(13005, 110065), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	out, err = call(rb, s, map[string]any{"codeStr": "  " + rollback + "  "})
	if err != nil || out.Response.Code != nil {
		t.Fatal("failed attempt consumed code", err, out.Response.Code)
	}
	award := out.Response.Data.(*gameplay.Award)
	if len(award.IDs) != 2 || len(out.Response.Changed) == 0 {
		t.Fatal("client direct award fields missing", out)
	}
	if out, err = call(ra, s, map[string]any{"codeStr": rollback}); err != nil || out.Response.Code == nil {
		t.Fatal("repeated claim accepted", err)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(s.Account, initial)
	if err != nil || gameplay.Get(saved, gameplay.Key(13005, 101000)) != gameplay.Get(before, gameplay.Key(13005, 101000))+7 || gameplay.Get(saved, gameplay.Key(13005, 110065)) != 1 {
		t.Fatal("reopen lost awards", err)
	}
	ledger, err := c.LoadOrCreate(redeemCodesAccount, redeemCodesInitial)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(ledger)
	if strings.Contains(string(snapshot), one) || strings.Contains(string(snapshot), rollback) {
		t.Fatal("raw codes written to claim ledger")
	}
	e.Now = func() time.Time { return time.Unix(now+101, 0) }
	if out, err = call(ra, sessions[1], map[string]any{"codeStr": one}); err != nil || out.Response.Code == nil {
		t.Fatal("expired code accepted", err)
	}
}
