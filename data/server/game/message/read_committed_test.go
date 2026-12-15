package message

import (
	"fmt"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
)

func TestReadCommittedIdentityFreshnessAndNoSideEffects(t *testing.T) {
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	init := func() *storage.Role {
		return &storage.Role{Account: "read-owner", ID: 81, Attributes: map[string]any{"1": int64(0), "2": int64(0)}}
	}
	if _, err = st.Transaction("read-owner", init, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	c := &Context{Store: st, Initialize: func(string) *storage.Role { t.Fatal("read initialized role"); return nil }}
	// Engine intentionally nil: no Sync/Observe/settlement can be called.
	reg := NewRegistry()
	queries := 0
	reg.Register("view", "rank", func(s *Session, q proto.Request) (Result, error) {
		return c.ReadCommitted(s, q, func(r *storage.Role) (any, error) { queries++; return gameplay.Get(r, 1), nil })
	})
	checks := 0
	s := &Session{Account: "read-owner", RoleID: 81, Authenticated: true, CheckAuth: func() bool { checks++; return true }}
	out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "view", Operation: "rank"})
	if err != nil || out.Response.Code != nil || checks != 1 || queries != 1 || len(out.Response.Changed) != 0 || len(out.Pushes) != 0 || c.NotificationCursor() != 0 {
		t.Fatal(out, err, checks, queries)
	}
	for _, bad := range []*Session{{Account: "read-owner", RoleID: 82, Authenticated: true}, {Account: "missing", RoleID: 81, Authenticated: true}, {Account: "read-owner", RoleID: 81}} {
		out, err = c.ReadCommitted(bad, proto.Request{}, func(*storage.Role) (any, error) { t.Fatal("unauthorized query ran"); return nil, nil })
		if err != nil || out.Response.Code == nil {
			t.Fatal(out, err)
		}
	}
	_, err = c.ReadCommitted(s, proto.Request{}, func(r *storage.Role) (any, error) { r.Set(1, 999); return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	roles, err := st.RolesByAccount([]string{"read-owner", "missing"})
	if err != nil || len(roles) != 1 || gameplay.Get(roles["read-owner"], 1) != 0 {
		t.Fatal("query copy leaked or missing role initialized", roles, err)
	}
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := int64(1); i <= 50; i++ {
			if _, er := st.Transaction("read-owner", init, func(r *storage.Role) error { r.Set(1, i); r.Set(2, i); return nil }); er != nil {
				failures <- er
				return
			}
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			_, er := c.ReadCommitted(s, proto.Request{}, func(r *storage.Role) (any, error) {
				if gameplay.Get(r, 1) != gameplay.Get(r, 2) {
					return nil, fmt.Errorf("torn committed role")
				}
				return nil, nil
			})
			if er != nil {
				failures <- er
				return
			}
		}
	}()
	wg.Wait()
	close(failures)
	for er := range failures {
		t.Fatal(er)
	}
	out, err = c.ReadCommitted(s, proto.Request{}, func(r *storage.Role) (any, error) { return gameplay.Get(r, 1), nil })
	if err != nil || out.Response.Data != int64(50) {
		t.Fatal("latest committed write invisible", out, err)
	}
	s.CheckAuth = func() bool { return false }
	out, err = reg.Dispatch(s, proto.Request{Module: "view", Operation: "rank"})
	if err != nil || out.Response.Code == nil || queries != 1 {
		t.Fatal("expired session passed registry", out, err)
	}
}
