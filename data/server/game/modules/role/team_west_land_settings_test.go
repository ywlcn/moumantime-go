package role

import (
	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestTeamWestLandClientSettings(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.LoadOrCreate("west-settings", func() *storage.Role { return user.Initial("west-settings") })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: s, Engine: &gameplay.Engine{Config: cfg}, Initialize: user.Initial}}).RegisterHandlers(reg)
	sess := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	cases := []struct {
		data []any
		ok   bool
	}{
		{[]any{8330, 867, 3330, 0, 4330, 0, 5330, 0, 6330, 0, 7330, 0, 14330, 0}, true},
		{[]any{4330, true, gameplay.Key(7330, 5), true, 14330, 2}, true},
		{[]any{8330, 868}, false}, {[]any{8330, "867"}, false},
		{[]any{gameplay.Key(8330, 1), 867}, false}, {[]any{gameplay.Key(7330, 6), true}, false},
		{[]any{14330, -1}, false}, {[]any{14330, true}, false}, {[]any{3330, 2}, false},
		{[]any{4330, false, 9330, 999}, false}, {[]any{13330, 2}, false},
	}
	for i, tc := range cases {
		b, er := msgpack.Marshal(tc.data)
		if er != nil {
			t.Fatal(er)
		}
		var data []any
		if er = msgpack.Unmarshal(b, &data); er != nil {
			t.Fatal(er)
		}
		out, er := reg.Dispatch(sess, proto.Request{Sequence: int64(i + 1), Module: "role", Operation: "updateDt", Data: data})
		if er != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatalf("case%d: %+v %v", i, out, er)
		}
	}
	saved, err := s.LoadOrCreate(r.Account, nil)
	if err != nil || gameplay.Get(saved, 8330) != 867 || gameplay.Get(saved, 4330) != 1 || gameplay.Get(saved, 14330) != 2 || gameplay.Get(saved, 9330) != 0 {
		t.Fatalf("persist/rollback: marker=%d filter=%d animation=%d team=%d err=%v", gameplay.Get(saved, 8330), gameplay.Get(saved, 4330), gameplay.Get(saved, 14330), gameplay.Get(saved, 9330), err)
	}
}
