package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestServerRoundClientCalendarAndMissingConfig(t *testing.T) {
	var s *storage.Store
	var err error
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		s, err = storage.OpenConfig(config)
	} else {
		s, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 10, 22, 16, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Now: func() time.Time { return now }}
	account := fmt.Sprintf("round-%d", time.Now().UnixNano())
	r, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(3061, now.Unix()); r.Set(16061, 7); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	actor := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	for _, tc := range []struct{ day, later, want int64 }{{1, 0, 1}, {7, 0, 1}, {8, 0, 0}, {8, 7, 2}, {13, 7, 2}, {14, 7, 3}, {21, 7, 4}, {0, 7, 0}} {
		_, err = s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.Set(3061, now.Add(-time.Duration(tc.day-1)*24*time.Hour).Unix())
			r.Set(17061, tc.later)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		persisted, err := s.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
		if err != nil {
			t.Fatal(err)
		}
		value, conditionErr := e.Value(persisted, []any{int64(318), []any{}})
		if tc.want == 0 && conditionErr == nil || tc.want != 0 && (conditionErr != nil || value != tc.want) {
			t.Fatalf("stored calendar condition %+v: %d %v", tc, value, conditionErr)
		}
		out, err := reg.Dispatch(actor, proto.Request{Sequence: 42, Module: "server", Operation: "getServerRound"})
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == 0 {
			if out.Response.Code == nil {
				t.Fatal("missing calendar accepted", tc)
			}
		} else if out.Response.Code != nil || out.Response.Data != tc.want || out.Response.Sequence != 42 {
			t.Fatalf("%+v: %+v", tc, out.Response)
		}
	}
	for _, data := range []any{1, map[string]any{"round": 1}} {
		out, err := reg.Dispatch(actor, proto.Request{Sequence: 43, Module: "server", Operation: "getServerRound", Data: data})
		if err != nil || out.Response.Code == nil {
			t.Fatal("invalid request accepted", err)
		}
	}
}
