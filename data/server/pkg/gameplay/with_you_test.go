package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func withYouFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role, *storage.Role) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	makeRole := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Account: fmt.Sprint("withyou-", id), Attributes: map[string]any{}}
		r.Set(Key(2004, 5026), 1)
		r.Set(1061, 1)
		if err := e.Grant(r, NewAward(), 137002, 30); err != nil {
			t.Fatal(err)
		}
		return r
	}
	return e, WithYouWorldInitial("withyou-world"), makeRole(41), makeRole(42)
}
func TestWithYouPairTravelAndOriginalFixture(t *testing.T) {
	e, w, a, b := withYouFixture(t)
	call := func(r, p *storage.Role, op string, x gameconfig.Row) any {
		v, err := e.WithYou(w, r, p, op, x)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return v
	}
	call(a, nil, "firstEnter", nil)
	call(b, nil, "firstEnter", nil)
	call(a, nil, "invite", gameconfig.Row{"invitee": b.ID})
	s, _ := e.withYouWorld(w)
	if !s.Members[b.ID].Incoming[a.ID] {
		t.Fatal("not invited")
	}
	call(b, a, "accept", gameconfig.Row{"inviter": a.ID})
	s, _ = e.withYouWorld(w)
	if s.Members[a.ID].Partner != b.ID || s.Members[b.ID].Partner != a.ID {
		t.Fatal("pair asymmetric")
	}
	if _, err := e.WithYou(w, a, b, "go", gameconfig.Row{"ten": true}); !IsRefusal(err) {
		t.Fatal("early ten", err)
	}
	for i := 0; i < 10; i++ {
		call(a, b, "go", gameconfig.Row{"ten": false})
	}
	call(a, b, "go", gameconfig.Row{"ten": true})
	if Get(a, Key(13005, 137002)) != 10 || Get(a, Key(13005, 137008)) != 20 || Get(a, 11144) != 200 || Get(b, 11144) != 200 {
		t.Fatal("real shared score or inventory")
	}
	before := Get(a, Key(13005, 101000))
	if _, err := e.WithYou(w, a, b, "claimSerendipity", gameconfig.Row{"size": int64(3)}); !IsRefusal(err) {
		t.Fatal("stale queue", err)
	}
	call(a, b, "claimSerendipity", gameconfig.Row{"size": int64(4)})
	if Get(a, Key(13005, 101000)) != before+5 {
		t.Fatal("adventure award")
	}
	snap, _ := e.WithYouSnapshot(w, a.ID)
	detail, err := e.GenericActivityDetail(a, 838)
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("WITHYOU_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(map[string]any{"snapshot": snap, "detail": detail})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	if err = e.WithYouLoginProject(w, a); err != nil {
		t.Fatal(err)
	}
	if Get(a, Key(4144, 838)) != 0 || Get(a, 11144) != 0 {
		t.Fatal("weekly stale bootstrap")
	}
}
func TestWithYouInviteToggleRejectAndRefusals(t *testing.T) {
	e, w, a, b := withYouFixture(t)
	for _, r := range []*storage.Role{a, b} {
		if _, err := e.WithYou(w, r, nil, "firstEnter", nil); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := e.WithYou(w, a, nil, "invite", gameconfig.Row{"invitee": b.ID}); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := e.withYouWorld(w)
	if len(s.Members[b.ID].Incoming) != 0 {
		t.Fatal("toggle failed")
	}
	e.WithYou(w, a, nil, "invite", gameconfig.Row{"invitee": b.ID})
	if _, err := e.WithYou(w, b, nil, "reject", gameconfig.Row{"invitee": []int64{a.ID}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WithYou(w, b, a, "accept", gameconfig.Row{"inviter": a.ID}); !IsRefusal(err) {
		t.Fatal("accept absent invite", err)
	}
	a.Set(Key(2004, 5026), 0)
	if _, err := e.WithYou(w, a, nil, "firstEnter", nil); !IsRefusal(err) {
		t.Fatal("lock", err)
	}
}
func TestWithYouConcurrentDebitAwardPairRollbackReopen(t *testing.T) {
	e, w, a, b := withYouFixture(t)
	suffix := fmt.Sprint(time.Now().UnixNano())
	a.Account += suffix
	b.Account += suffix
	w.Account += suffix
	a.ID += time.Now().UnixNano() % 1000000000
	b.ID = a.ID + 1
	dir := t.TempDir()
	one, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	two, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	two = one
	config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if config != "" {
		one, err = storage.OpenConfig(config)
		if err != nil {
			t.Fatal(err)
		}
		two, err = storage.OpenConfig(config)
		if err != nil {
			t.Fatal(err)
		}
	}
	makers := map[string]func() *storage.Role{a.Account: func() *storage.Role { return a }, b.Account: func() *storage.Role { return b }, w.Account: func() *storage.Role { return w }}
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acct := range []string{a.Account, b.Account} {
			if _, er := e.WithYou(rs[w.Account], rs[acct], nil, "firstEnter", nil); er != nil {
				return er
			}
		}
		if _, er := e.WithYou(rs[w.Account], rs[a.Account], nil, "invite", gameconfig.Row{"invitee": b.ID}); er != nil {
			return er
		}
		_, er := e.WithYou(rs[w.Account], rs[b.Account], rs[a.Account], "accept", gameconfig.Row{"inviter": a.ID})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	mutate := func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[a.Account], nonce, 7, "withYou.go", gameconfig.Row{"ten": false}, func(c *storage.Role) (any, error) {
			return e.WithYou(rs[w.Account], c, rs[b.Account], "go", gameconfig.Row{"ten": false})
		})
		return er
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := one
			if i%2 == 1 {
				st = two
			}
			_, er := st.TransactionMany(makers, mutate)
			errs <- er
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	current, err := one.TransactionMany(makers, func(rs map[string]*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if Get(current[a.Account], Key(13005, 137002)) != 29 || Get(current[a.Account], Key(13005, 137008)) != 1 || Get(current[b.Account], 11144) != 10 {
		t.Fatal("duplicate debit/award or peer score")
	}
	before, _ := json.Marshal(current)
	_, err = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.WithYou(rs[w.Account], rs[a.Account], rs[b.Account], "go", gameconfig.Row{"ten": false}); er != nil {
			return er
		}
		return errors.New("abort")
	})
	if err == nil {
		t.Fatal("rollback")
	}
	third, err := storage.New(dir)
	if config != "" {
		third, err = storage.OpenConfig(config)
	}
	if err != nil {
		t.Fatal(err)
	}
	after, err := third.TransactionMany(makers, mutate)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(after)
	if string(raw) != string(before) {
		t.Fatal("reopen/rollback/receipt mismatch")
	}
	t.Log("real paired travel:16 dual-store partial-inventory retries, Grant, peer score, rollback, third-store replay passed")
}
