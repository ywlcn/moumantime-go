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

func TestTransportNativeNewTagRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	const account = "transport-native-new-tag"
	var item int64
	r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8012), 1)
		if er := e.Grant(r, gameplay.NewAward(), 171301, 1); er != nil {
			return er
		}
		out, er := e.Transport(r, "draw", 1, 1, false, nil)
		if er != nil {
			return er
		}
		for _, key := range out.(map[string]any)["awardData"].([]*gameplay.Award)[0].IDs {
			if cfg.Get("TransportSpecialty", key/100000) != nil {
				item = key / 100000
				break
			}
		}
		return nil
	})
	if err != nil || item == 0 {
		t.Fatal("real draw", item, err)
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
	key := gameplay.Key(5317, item)
	for _, tc := range []struct {
		v    any
		want int64
	}{{int64(1), 1}, {int64(0), 0}, {true, 1}, {false, 0}} {
		if out := call([]any{key, tc.v}); out.Response.Code != nil {
			t.Fatal("native tag rejected", tc, out)
		}
		if gameplay.Get(load(), key) != tc.want {
			t.Fatal("tag not saved", tc)
		}
	}
	var unowned int64
	for _, row := range cfg.Tables["TransportSpecialty"] {
		if row.N("tid") != item {
			unowned = row.N("tid")
			break
		}
	}
	if unowned == 0 {
		t.Fatal("missing second specialty fixture")
	}
	for _, data := range [][]any{{key, int64(2)}, {key, int64(-1)}, {key, "1"}, {key, 0.5}, {int64(5317), true}, {gameplay.Key(5317, 999), true}, {gameplay.Key(5317, unowned), int64(1)}, {key, true, gameplay.Key(5317, unowned), true}} {
		before := load().Attributes
		if out := call(data); out.Response.Code == nil {
			t.Fatal("invalid/unearned tag accepted", data)
		}
		if !reflect.DeepEqual(before, load().Attributes) {
			t.Fatal("failed batch changed tags", data)
		}
	}
	now = now.AddDate(0, 0, 7)
	if out := call([]any{key, int64(1)}); out.Response.Code == nil {
		t.Fatal("previous-period item accepted as newly earned")
	}
}
