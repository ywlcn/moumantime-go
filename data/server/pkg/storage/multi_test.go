package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestMultiRoleTwoFullGuilds(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inits := map[string]func() *Role{}
	for i := 0; i < 81; i++ {
		id, account := int64(i+1), fmt.Sprintf("guild-%d", i)
		inits[account] = func() *Role { return &Role{ID: id, Account: account, Attributes: map[string]any{}} }
	}
	_, err = s.TransactionMany(inits, func(roles map[string]*Role) error {
		for _, r := range roles {
			r.Set(1052, 42)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for account, init := range inits {
		r, err := s.LoadOrCreate(account, init)
		if err != nil || fmt.Sprint(r.Attributes["1052"]) != "42" {
			t.Fatalf("participant not persisted: %s %v", account, err)
		}
	}
}

func TestMultiRoleRefusalConcurrencyAndRecovery(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *Role{
		"a": func() *Role {
			return &Role{ID: 1, Account: "a", Attributes: map[string]any{}, State: map[string]int64{"balance": 100}}
		},
		"b": func() *Role {
			return &Role{ID: 2, Account: "b", Attributes: map[string]any{}, State: map[string]int64{"balance": 0}}
		},
	}
	_, err = s.TransactionMany(inits, func(rs map[string]*Role) error { rs["a"].State["balance"] = 0; return errors.New("refused") })
	if err == nil {
		t.Fatal("refusal ignored")
	}
	a, err := s.LoadOrCreate("a", inits["a"])
	if err != nil || a.State["balance"] != 100 {
		t.Fatal("failed transaction published", a, err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.TransactionMany(inits, func(rs map[string]*Role) error { rs["a"].State["balance"]--; rs["b"].State["balance"]++; return nil })
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	a, _ = s.LoadOrCreate("a", inits["a"])
	b, _ := s.LoadOrCreate("b", inits["b"])
	if a.State["balance"] != 80 || b.State["balance"] != 20 {
		t.Fatal("concurrent transfer lost")
	}
	// Simulate a crash after journal publication and only one participant write.
	a.State["balance"] = 70
	b.State["balance"] = 30
	journal, _ := json.Marshal(map[string]*Role{"a": a, "b": b})
	if err = os.WriteFile(filepath.Join(dir, "multi-commit.json"), journal, 0600); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(a)
	if err = os.WriteFile(s.file("a"), data, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = reopened.LoadOrCreate("a", inits["a"])
	b, _ = reopened.LoadOrCreate("b", inits["b"])
	if a.State["balance"] != 70 || b.State["balance"] != 30 {
		t.Fatal("partial commit not recovered")
	}
	if _, err = os.Stat(filepath.Join(dir, "multi-commit.json")); !os.IsNotExist(err) {
		t.Fatal("journal not cleared")
	}
}
