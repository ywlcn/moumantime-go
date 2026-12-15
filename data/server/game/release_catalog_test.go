package game_test

import (
	"encoding/json"
	"reflect"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestReleaseCatalogQueriesAreStableAndReadOnly(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.LoadOrCreate("release-query", func() *storage.Role { return user.Initial("release-query") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	session := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	for _, module := range []string{"decorate", "book"} {
		out, err := reg.Dispatch(session, proto.Request{Sequence: 18, Module: module, Operation: "releaseRecord"})
		if err != nil || out.Response.Code != nil || out.Response.Sequence != 18 {
			t.Fatal(out, err)
		}
		fields := map[string]string{"unlockBookIds": "Book"}
		if module == "decorate" {
			fields = map[string]string{"unlockHeadIds": "LeaderHead", "unlockBorderIds": "LeaderBorder", "unlockBubbleIds": "LeaderBubble", "unlockBadgeIds": "LeaderBadge"}
		}
		data := out.Response.Data.(map[string]any)
		for field, table := range fields {
			ids := data[field].([]int64)
			if len(ids) != len(cfg.Index[table]) {
				t.Fatal(field, "catalog incomplete")
			}
			for i, id := range ids {
				if cfg.Get(table, id) == nil || (i > 0 && ids[i-1] >= id) {
					t.Fatal(field, "invalid ordering", id)
				}
			}
		}
		bad, err := reg.Dispatch(session, proto.Request{Sequence: 19, Module: module, Operation: "releaseRecord", Data: map[string]any{"unlock": true}})
		if err != nil || bad.Response.Code == nil {
			t.Fatal("mutation payload accepted", err)
		}
		again, err := reg.Dispatch(session, proto.Request{Sequence: 20, Module: module, Operation: "releaseRecord", Data: map[string]any{}})
		if err != nil || !reflect.DeepEqual(out.Response.Data, again.Response.Data) {
			t.Fatal("query unstable", err)
		}
	}
	after, err := s.LoadOrCreate(r.Account, func() *storage.Role { return user.Initial(r.Account) })
	beforeJSON, _ := json.Marshal(r.Attributes)
	afterJSON, _ := json.Marshal(after.Attributes)
	if err != nil || string(beforeJSON) != string(afterJSON) {
		t.Fatal("release query granted or changed state", err)
	}
}
