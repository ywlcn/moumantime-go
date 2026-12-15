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

func TestTransportNativeAreaUnlockRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { store.Close() }()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }}
	const account = "transport-area-unlock"
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8012), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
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
	key := gameplay.Key(6317, 1)
	for _, value := range []any{true, false, int64(1), int64(0), true} {
		if out := call([]any{key, value}); out.Response.Code != nil {
			t.Fatal("native unlock animation rejected", value, out)
		}
		want := int64(0)
		if value == true || value == int64(1) {
			want = 1
		}
		if gameplay.Get(load(), key) != want {
			t.Fatal("animation flag not persisted", value)
		}
	}
	var locked int64
	for _, row := range cfg.Tables["TransportRegion"] {
		if row.N("unlock_require_area") > 0 && row.N("unlock_require_count") > 0 {
			locked = row.N("tid")
			break
		}
	}
	if locked == 0 {
		t.Fatal("missing locked region fixture")
	}
	for _, data := range [][]any{{key, int64(2)}, {key, int64(-1)}, {key, "1"}, {key, 0.5}, {int64(6317), true}, {gameplay.Key(6317, 999), true}, {gameplay.Key(6317, locked), true}, {key, false, gameplay.Key(6317, locked), true}} {
		before := load().Attributes
		if out := call(data); out.Response.Code == nil {
			t.Fatal("invalid or locked flag accepted", data)
		}
		if !reflect.DeepEqual(before, load().Attributes) {
			t.Fatal("refusal changed role", data)
		}
	}
	// Native _resetDt clears all prior area animation flags, including locked areas.
	if out := call([]any{gameplay.Key(6317, locked), false}); out.Response.Code != nil {
		t.Fatal("reset refused", out)
	}
	if _, err := store.Transaction(account, nil, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8012), 0); return nil }); err != nil {
		t.Fatal(err)
	}
	if out := call([]any{key, true}); out.Response.Code == nil {
		t.Fatal("locked activity accepted")
	}
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(load(), key) != 1 {
		t.Fatal("flag lost after JSON store reopen")
	}
}
