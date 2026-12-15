package storage

import (
	"sync"
	"testing"
)

func TestInvitationsDurableConcurrentBinding(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.PlayerInviteCode("owner")
	if err != nil || len(first) != 32 {
		t.Fatal("code", err)
	}
	other, err := s.PlayerInviteCode("other")
	if err != nil || first == other {
		t.Fatal("code collision", err)
	}
	if err = s.AcceptInvitation("owner", first); err != nil {
		t.Fatal(err)
	}
	if err = s.AcceptInvitation("guest", "invalid"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.AcceptInvitation("guest", first); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s, err = New(dir)
	if err != nil {
		t.Fatal(err)
	}
	code, err := s.PlayerInviteCode("owner")
	if err != nil || code != first {
		t.Fatal("code changed on restart", err)
	}
	if err = s.AcceptInvitation("guest", other); err != nil {
		t.Fatal(err)
	}
	if err = s.AcceptInvitation("guest", first); err != nil {
		t.Fatal(err)
	}
	for account, want := range map[string]int64{"owner": 1, "other": 0, "guest": 0} {
		got, err := s.InvitationCount(account)
		if err != nil || got != want {
			t.Fatalf("%s count %d want %d: %v", account, got, want, err)
		}
	}
}
