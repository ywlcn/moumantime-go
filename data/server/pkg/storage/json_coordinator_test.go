package storage

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func coordinatorRole(account string) func() *Role {
	return func() *Role { return &Role{ID: 1, Account: account, State: map[string]int64{"n": 0}} }
}
func coordinatorStores(t *testing.T) (*Store, *Store) {
	t.Helper()
	dir := t.TempDir()
	a, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(filepath.Join(dir, "."))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	if a.json != b.json {
		t.Fatal("same directory has separate coordinator")
	}
	return a, b
}

func TestJSONCoordinatorTwoStoresSameAccount(t *testing.T) {
	a, b := coordinatorStores(t)
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction("same", coordinatorRole("same"), func(r *Role) error { r.State["n"]++; return nil })
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	r, err := a.LoadOrCreate("same", coordinatorRole("same"))
	if err != nil || r.State["n"] != 40 {
		t.Fatal("lost update", r, err)
	}
	if len(a.json.accounts) != 0 {
		t.Fatal("idle account locks retained")
	}
}

func TestJSONCoordinatorCloseDrainsAndRejectsReuse(t *testing.T) {
	a, b := coordinatorStores(t)
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := a.Transaction("close", coordinatorRole("close"), func(*Role) error { close(entered); <-release; return nil })
		finished <- err
	}()
	<-entered
	closed := make(chan struct{})
	go func() { a.Close(); close(closed) }()
	select {
	case <-closed:
		close(release)
		t.Fatal("close did not drain active transaction")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	<-closed
	if _, err := a.LoadOrCreate("close", coordinatorRole("close")); err == nil {
		t.Fatal("closed store reused directory lease")
	}
	if _, err := b.LoadOrCreate("close", coordinatorRole("close")); err != nil {
		t.Fatal("closing one store broke another", err)
	}
}

func TestJSONCoordinatorIndependentRolesAndAuth(t *testing.T) {
	a, b := coordinatorStores(t)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := a.Transaction("held", coordinatorRole("held"), func(*Role) error { close(entered); <-release; return nil })
		done <- err
	}()
	<-entered
	defer func() {
		close(release)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	other := make(chan error, 1)
	go func() {
		_, err := b.Transaction("other", coordinatorRole("other"), func(*Role) error { return nil })
		other <- err
	}()
	select {
	case err := <-other:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("different account serialized")
	}
	auth := make(chan error, 1)
	go func() { auth <- b.CreateAccount(Account{Username: "parallel-auth", RoleAccount: "other"}) }()
	select {
	case err := <-auth:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("role transaction blocked auth")
	}
	// Conversely an auth callback must not exclude role work.
	authEntered, authRelease := make(chan struct{}), make(chan struct{})
	go func() {
		auth <- a.authJSON(func(*authFile) error { close(authEntered); <-authRelease; return nil }, false)
	}()
	<-authEntered
	go func() {
		_, err := b.Transaction("third", coordinatorRole("third"), func(*Role) error { return nil })
		other <- err
	}()
	select {
	case err := <-other:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		close(authRelease)
		t.Fatal("auth blocked role transaction")
	}
	close(authRelease)
	if err := <-auth; err != nil {
		t.Fatal(err)
	}
}

func TestJSONCoordinatorMultiSnapshotAndFailureRecovery(t *testing.T) {
	a, b := coordinatorStores(t)
	inits := map[string]func() *Role{"a": coordinatorRole("a"), "b": coordinatorRole("b")}
	if _, err := a.TransactionMany(inits, func(map[string]*Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			_, err := a.TransactionMany(inits, func(rs map[string]*Role) error { rs["a"].State["n"]++; rs["b"].State["n"]++; return nil })
			if err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := 0; i < 30; i++ {
		rs, err := b.RolesByAccount([]string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		if rs["a"].State["n"] != rs["b"].State["n"] {
			t.Fatal("mixed targeted snapshot")
		}
		all, err := b.RankingRoles()
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 2 || all[0].State["n"] != all[1].State["n"] {
			t.Fatal("mixed ranking snapshot")
		}
	}
	wg.Wait()
	refusal := errors.New("refused")
	if _, err := a.TransactionMany(inits, func(rs map[string]*Role) error { rs["a"].State["n"] = 999; return refusal }); !errors.Is(err, refusal) {
		t.Fatal(err)
	}
	// Cause roll-forward to fail after the commit point, on a fresh participant.
	inits["blocked"] = coordinatorRole("blocked")
	_, err := a.TransactionMany(inits, func(rs map[string]*Role) error {
		for _, r := range rs {
			r.State["n"] = 77
		}
		return os.Mkdir(a.file("blocked"), 0700)
	})
	if err == nil {
		t.Fatal("expected journal application failure")
	}
	if _, err = b.LoadOrCreate("unrelated", coordinatorRole("unrelated")); err == nil {
		t.Fatal("read bypassed failed journal")
	}
	if _, err = b.RankingRoles(); err == nil {
		t.Fatal("scan bypassed failed journal")
	}
	if _, err = b.RolesByAccount([]string{"a"}); err == nil {
		t.Fatal("lookup bypassed failed journal")
	}
	if err = os.Remove(a.file("blocked")); err != nil {
		t.Fatal(err)
	}
	if _, err = b.LoadOrCreate("unrelated", coordinatorRole("unrelated")); err != nil {
		t.Fatal(err)
	}
	rs, err := b.RolesByAccount([]string{"a", "b", "blocked"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if r.State["n"] != 77 {
			t.Fatal("failed recovery", r)
		}
	}
	if _, err = os.Stat(filepath.Join(a.dir, "multi-commit.json")); !os.IsNotExist(err) {
		t.Fatal("journal remains", err)
	}
}
