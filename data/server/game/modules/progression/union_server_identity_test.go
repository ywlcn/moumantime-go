package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestUnionCacheDeploymentIdentity(t *testing.T) {
	identity, err := serveridentity.New(7, 23, []int64{7, 41, 51})
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for id, server := range map[int64]int64{101: 41, 102: 51, 103: 61} {
		id, server := id, server
		_, err = st.Transaction(string(rune(id)), func() *storage.Role {
			return &storage.Role{ID: id, Account: string(rune(id)), Attributes: map[string]any{}}
		}, func(r *storage.Role) error { r.Set(1061, server); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	guilds := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{
		1: {ID: 1, Leader: 101, Members: map[int64]gameplay.UnionMember{102: {ID: 102}}},
		2: {ID: 2, Leader: 999, Members: map[int64]gameplay.UnionMember{102: {ID: 102}}},
		3: {ID: 3, Leader: 998, Members: map[int64]gameplay.UnionMember{}},
		4: {ID: 4, Leader: 103, Members: map[int64]gameplay.UnionMember{103: {ID: 103}}},
	}}
	_, err = st.Transaction(unionAccount, unionInitial, func(r *storage.Role) error {
		raw, er := json.Marshal(guilds)
		r.Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: &gameplay.Engine{Identity: identity}}}).registerUnions(reg)
	out, err := reg.Dispatch(&message.Session{Authenticated: true, Account: "caller", RoleID: 777}, proto.Request{Sequence: 1, Module: "cache", Operation: "getUnion", Data: map[string]any{"ids": []any{int64(1), int64(2), int64(3), int64(4)}}})
	if err != nil || out.Response.Code != nil {
		t.Fatal(out, err)
	}
	rows := out.Response.Data.(map[string]any)["caches"].([]any)
	for i, want := range []int64{41, 51, 7, 61} {
		if rows[i].(map[string]any)["serverId"] != want {
			t.Fatal("leader/member/config priority or cross-union identity leaked", rows)
		}
	}
}
