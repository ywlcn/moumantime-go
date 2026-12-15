package game_test

import (
	"testing"

	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestPeopleChartClientPersonIDAndReopen(t *testing.T) {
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
	r, err := s.LoadOrCreate("people-chart", func() *storage.Role { return user.Initial("people-chart") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	seed := func(age, count int64) {
		t.Helper()
		_, err := s.Transaction(r.Account, nil, func(p *storage.Role) error {
			p.Set(1007, age)
			for _, leader := range cfg.Tables["Leader"] {
				if cfg.Get("LeaderAge", leader.N("leader_age")).N("age") == age {
					p.Set(5001, leader.N("tid"))
					break
				}
			}
			p.Set(gameplay.Key(13005, 100000), count)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	call := func(data any, want bool) {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "peopleChart", Operation: "unlock", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("data=%v want=%v code=%v err=%v", data, want, out.Response.Code, err)
		}
	}
	_, err = s.Transaction(r.Account, nil, func(p *storage.Role) error {
		for id := int64(1); id <= 4; id++ {
			p.Set(gameplay.Key(1019, id), 1)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seed(1, 1400)
	call(map[string]any{"tid": int64(1)}, false)
	seed(2, 1399)
	call(map[string]any{"tid": int64(1)}, false)
	seed(2, 1400)
	for _, data := range []any{nil, map[string]any{"tid": int64(1002)}, map[string]any{"tid": int64(0)}, map[string]any{"tid": int64(5)}, map[string]any{"tid": int64(1), "age": int64(9)}} {
		call(data, false)
	}
	call(map[string]any{"tid": int64(1)}, true)
	// A subsequent command must still satisfy the next age's original gates.
	call(map[string]any{"tid": int64(1)}, false)
	seed(3, 4999)
	call(map[string]any{"tid": int64(1)}, false)
	seed(3, 5000)
	call(map[string]any{"tid": int64(1)}, true)
	reopened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	p, err := reopened.LoadOrCreate(r.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(p, gameplay.Key(1019, 1)) != 3 || gameplay.Get(p, gameplay.Key(1019, 2)) != 1 {
		t.Fatal("wrong person or age persisted")
	}
	if gameplay.Get(p, gameplay.Key(13005, 100000)) != 5000 {
		t.Fatal("activation consumed population")
	}
}
