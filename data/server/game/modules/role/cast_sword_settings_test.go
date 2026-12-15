package role

import (
	"encoding/json"
	"testing"
	"time"

	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestCastSwordFirstResultSettingRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	r, err := store.Transaction("sword-first-result", func() *storage.Role { return user.Initial("sword-first-result") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8031), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).RegisterHandlers(reg)
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	call := func(seq int64, data []any, success bool) {
		t.Helper()
		before, _ := store.LoadOrCreate(r.Account, nil)
		beforeJSON, _ := json.Marshal(before)
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "role", Operation: "updateDt", Data: data})
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatalf("seq %d: %v %v", seq, out.Response.Code, er)
		}
		if !success {
			after, _ := store.LoadOrCreate(r.Account, nil)
			afterJSON, _ := json.Marshal(after)
			if string(beforeJSON) != string(afterJSON) {
				t.Fatal("refusal changed role")
			}
		}
	}
	call(1, []any{int64(1331), int64(839)}, true)
	call(2, []any{int64(1331), int64(839)}, true)
	for i, data := range [][]any{
		{int64(1331), int64(0)}, {int64(1331), int64(840)},
		{gameplay.Key(1331, 839), int64(839)}, {int64(1331), "839"},
		{int64(1331), true}, {int64(1331), 839.5},
		{int64(5331), int64(9999)}, {int64(2331), int64(103000)},
	} {
		call(int64(i+3), data, false)
	}
	saved, err := store.LoadOrCreate(r.Account, nil)
	if err != nil || gameplay.Get(saved, 1331) != 839 || gameplay.Get(saved, 5331) != 0 {
		t.Fatal("marker/score", err)
	}
	store.Close()
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	saved, err = reopened.LoadOrCreate(r.Account, nil)
	if err != nil || gameplay.Get(saved, 1331) != 839 {
		t.Fatal("marker not persisted", err)
	}
}
