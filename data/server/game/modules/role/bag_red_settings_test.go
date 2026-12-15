package role

import (
	"reflect"
	"testing"
	"time"

	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestBagRedDirtyPreferenceRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const account = "bag-red-dirty"
	r, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: store, Engine: e, Initialize: user.Initial}}).RegisterHandlers(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	var seq int64
	call := func(data []any) message.Result {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "role", Operation: "updateDt", Data: data})
		if er != nil {
			t.Fatal(er)
		}
		return out
	}
	load := func() *storage.Role {
		r, er := store.LoadOrCreate(account, nil)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	for _, tc := range []struct {
		value any
		want  int64
	}{{int64(1), 1}, {int64(0), 0}, {true, 1}, {false, 0}} {
		if out := call([]any{int64(1090), tc.value}); out.Response.Code != nil {
			t.Fatal("native scalar rejected", tc, out)
		}
		if got := gameplay.Get(load(), 1090); got != tc.want {
			t.Fatal("red dot not persisted", tc, got)
		}
	}
	if out := call([]any{"1090", true}); out.Response.Code != nil {
		t.Fatal("canonical dirty key", out)
	}
	for _, data := range [][]any{
		{int64(1090), int64(-1)}, {int64(1090), int64(2)}, {int64(1090), 0.5},
		{int64(1090), "1"}, {int64(1090), nil}, {gameplay.Key(1090, 1), true},
		{int64(2090), int64(-1)}, // Adjacent notification field keeps its own bound.
		{int64(1090), false, gameplay.Key(13005, 101035), int64(999)},
		{int64(56001), int64(123), int64(1090), int64(2)},
		{int64(1090), false, int64(1090), int64(2)},
		{int64(1090), false, gameplay.Key(1090, 1), true},
	} {
		before := load().Attributes
		if out := call(data); out.Response.Code == nil {
			t.Fatal("invalid setting accepted", data, out)
		}
		if after := load().Attributes; !reflect.DeepEqual(before, after) {
			t.Fatal("refused batch leaked mutations", data)
		}
	}
}
