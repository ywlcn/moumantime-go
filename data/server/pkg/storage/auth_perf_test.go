package storage

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func BenchmarkJSONAuthSession(b *testing.B) {
	benchmarkJSONAuthSession(b, false)
}

func BenchmarkJSONAuthSessionLegacy(b *testing.B) {
	benchmarkJSONAuthSession(b, true)
}

func benchmarkJSONAuthSession(b *testing.B, legacy bool) {
	for _, count := range []int{100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			s, err := New(b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			token := strings.Repeat("a", 64)
			err = s.authJSON(func(f *authFile) error {
				for i := 0; i < count; i++ {
					name := fmt.Sprintf("load-%d", i)
					f.Accounts[name] = Account{Username: name, RoleAccount: name}
					f.Sessions[fmt.Sprintf("%064d", i)] = authSession{Username: name, Expires: time.Now().Add(time.Hour).Unix()}
				}
				f.Sessions[accountKey(token)] = authSession{Username: "load-0", Expires: time.Now().Add(time.Hour).Unix()}
				return nil
			}, true)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			auth := s.AuthSession
			if legacy {
				// Preserve the previous two-read implementation for paired measurements.
				auth = func(token string) (Account, error) {
					if len(token) != 64 {
						return Account{}, ErrNoAccount
					}
					var name string
					err := s.authJSON(func(f *authFile) error {
						x, ok := f.Sessions[accountKey(token)]
						if !ok || x.Revoked || x.Expires <= time.Now().Unix() {
							return ErrNoAccount
						}
						name = x.Username
						return nil
					}, false)
					if err != nil {
						return Account{}, err
					}
					return s.Account(name)
				}
			}
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if a, err := auth(token); err != nil || a.Username != "load-0" {
						b.Error("authentication failed", err)
					}
				}
			})
		})
	}
}

func TestJSONAuthSessionRevocationAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("b", 64)
	if err = s.CreateAccount(Account{Username: "auth-check", RoleAccount: "role-check"}); err != nil {
		t.Fatal(err)
	}
	if err = s.CreateAuthSession(token, "auth-check", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if a, err := s.AuthSession(token); err != nil || a.RoleAccount != "role-check" {
		t.Fatal(a, err)
	}
	if err = s.RevokeAuthSession(token); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AuthSession(token); err != ErrNoAccount {
		t.Fatal("revoked session accepted", err)
	}
	s.Close()
	s, err = New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.AuthSession(token); err != ErrNoAccount {
		t.Fatal("revoked session resurrected", err)
	}
	if err = s.CreateAuthSession(token, "auth-check", time.Now().Add(-time.Second).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AuthSession(token); err != ErrNoAccount {
		t.Fatal("expired session accepted", err)
	}
	if err = s.CreateAuthSession(token, "missing", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AuthSession(token); err != ErrNoAccount {
		t.Fatal("missing account accepted", err)
	}
}
