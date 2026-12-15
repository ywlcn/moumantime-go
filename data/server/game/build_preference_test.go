package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestBuildBatchPreferenceOriginalChoicesAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	r, err := s.LoadOrCreate("batch-pref", func() *storage.Role { return user.Initial("batch-pref") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	call := func(values []any) bool {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "role", Operation: "updateDt", Data: values})
		if err != nil {
			t.Fatal(err)
		}
		return out.Response.Code == nil
	}
	if !call([]any{int64(32020), int64(1)}) {
		t.Fatal("startup default rejected")
	}
	for _, row := range cfg.Tables["BuildLvBatch"] {
		id := row.N("tid")
		_, args := gameplay.Args(row["unlock_con"])
		level := gameconfig.Number(args[0])
		if id > 1 {
			_, err = s.Transaction(r.Account, nil, func(r *storage.Role) error { r.Set(5001, level-1); return nil })
			if err != nil {
				t.Fatal(err)
			}
			if call([]any{int64(32020), id}) {
				t.Fatal("locked choice accepted", id)
			}
		}
		_, err = s.Transaction(r.Account, nil, func(r *storage.Role) error { r.Set(5001, level); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if !call([]any{int64(32020), id, int64(36020), id}) || !call([]any{int64(36020), int64(0)}) {
			t.Fatal("configured choice or notice clear rejected", id)
		}
	}
	for _, values := range [][]any{{int64(32020), int64(0)}, {int64(32020), int64(6)}, {int64(132020), int64(1)}, {int64(36020), int64(-1)}, {int64(36020), int64(6)}, {int64(32020), int64(1), int64(36020), int64(999)}} {
		if call(values) {
			t.Fatal("invalid setting accepted", values)
		}
	}
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	p, err := reopened.LoadOrCreate(r.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, 32020) != 5 || gameplay.Get(p, 36020) != 0 {
		t.Fatal("invalid batch partially saved or setting lost")
	}
}
