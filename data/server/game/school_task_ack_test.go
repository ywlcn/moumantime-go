package game_test

import (
	"fmt"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestSchoolTaskAckAllConditionKinds(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var child int64
	for _, row := range cfg.Tables["SchoolChild"] {
		if row.N("school") == 702 {
			child = row.N("tid")
			break
		}
	}
	if child == 0 {
		t.Fatal("missing original school child")
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	for _, tc := range []struct{ task, field, value, initial int64 }{
		{1, 23112, 15, 10}, {2, gameplay.Key(3112, child), 4, 0}, {4, gameplay.Key(2112, 702), 2, 0},
		{5, gameplay.Key(5112, 102033), 702, 0}, {6, 6112, 1, 0}, {8, gameplay.Key(21112, 701), 1, 0},
		{17, gameplay.Key(26112, 1), 1, 0}, {20, 34112, 1001, 0}, {26, 22112, 1, 0},
	} {
		t.Run(fmt.Sprint(tc.task), func(t *testing.T) {
			account := fmt.Sprintf("school-task-%d", tc.task)
			initial := func() *storage.Role { return user.Initial(account) }
			r, err := s.Transaction(account, initial, func(p *storage.Role) error {
				p.Set(gameplay.Key(2004, 3101), 1)
				p.Set(10112, tc.task)
				p.Set(11112, tc.initial)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			call := func(data any, want bool) {
				t.Helper()
				out, err := reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "school", Operation: "setTaskFull", Data: data})
				if err != nil || (out.Response.Code == nil) != want {
					t.Fatalf("ack %v %v", out.Response.Code, err)
				}
			}
			call(nil, false)
			_, err = s.Transaction(account, initial, func(p *storage.Role) error {
				if tc.task == 5 {
					// A real teacher condition requires an owned giant in a built school.
					p.Set(gameplay.Key(1022, 102033), 1)
					p.Set(gameplay.Key(1112, 702), true)
					p.Set(gameplay.Key(9112, 102033), 1)
				}
				p.Set(tc.field, tc.value)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			call(map[string]any{"task": tc.task}, false)
			call(nil, true)
			call(map[string]any{}, true)
			p, err := s.LoadOrCreate(account, initial)
			if err != nil {
				t.Fatal(err)
			}
			if gameplay.Get(p, 12112) != 1 || gameplay.Get(p, 10112) != tc.task || gameplay.Get(p, gameplay.Key(13005, 110198)) != 0 {
				t.Fatal("ack changed task or granted reward")
			}
		})
	}
}
