package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestYanFireGroupConfiguredAndUnassigned(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	custom, err := serveridentity.New(77, 9, []int64{77, 88})
	if err != nil {
		t.Fatal(err)
	}
	for _, identity := range []serveridentity.Config{{}, custom} {
		e := &Engine{Config: cfg, Identity: identity, Now: func() time.Time { return time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC) }}
		world := &storage.Role{ID: 90001, Account: "group-world", Attributes: map[string]any{}}
		actor := &storage.Role{ID: 101, Account: "group-owner", Attributes: map[string]any{}}
		actor.Set(1061, identity.ServerID())
		actor.Set(5015, 1)
		actor.Set(Key(2004, 116), 1)
		actor.Set(Key(13005, 101000), 10000)
		actor.Set(Key(2004, 5038), 1)
		flag := int64(0)
		for _, row := range cfg.Tables["UnionFlag"] {
			if row.N("limit_lv") == 0 && row.N("item") == 0 {
				flag = row.N("tid")
				break
			}
		}
		if _, err = e.UnionCommand(world, map[string]*storage.Role{actor.Account: actor}, actor, "create", map[string]any{"name": "烽火组测", "declare": "真实建会", "flag": flag, "randAdd": true}); err != nil {
			t.Fatal(err)
		}
		result, err := e.YanFireActivityGroup(world, actor)
		if err != nil {
			t.Fatal(err)
		}
		view := result.(map[string]any)
		if view["groupId"] != identity.GroupID() || !reflect.DeepEqual(view["serverList"], identity.ServerList()) {
			t.Fatal("wrong configured frozen group", view)
		}
		guild := view["unionInfoList"].([]any)[0].(map[string]any)
		if guild["campId"] != int64(0) {
			t.Fatal("group configuration changed unchosen camp", guild)
		}
		outsider := &storage.Role{ID: 102, Account: "group-outsider", Attributes: map[string]any{}}
		outsider.Set(1061, identity.ServerID())
		outsider.Set(Key(2004, 5038), 1)
		result, err = e.YanFireActivityGroup(world, outsider)
		if err != nil {
			t.Fatal(err)
		}
		view = result.(map[string]any)
		if view["groupId"] != int64(0) || !reflect.DeepEqual(view["serverList"], identity.ServerList()) || len(view["unionInfoList"].([]any)) != 0 {
			t.Fatal("unassigned group must stay zero", view)
		}
	}
}
