package game_test

import (
	"encoding/json"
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

func TestUnionCacheIndexedMemberBatches(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{}}
	for guild := int64(1); guild <= 2; guild++ {
		g := &gameplay.UnionData{ID: guild, Name: fmt.Sprint(guild), Members: map[int64]gameplay.UnionMember{}}
		u.Guilds[guild] = g
		for i := int64(1); i <= 81; i++ {
			id := guild*1000 + i
			account := fmt.Sprintf("cache-%d", id)
			_, er := s.LoadOrCreate(account, func() *storage.Role {
				r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
				r.Set(62099, 100)
				return r
			})
			if er != nil {
				t.Fatal(er)
			}
			g.Members[id] = gameplay.UnionMember{ID: id, Account: account}
		}
	}
	// A stale member ID associated with another account must not add power.
	m := u.Guilds[1].Members[1001]
	m.Account = "stale-account"
	u.Guilds[1].Members[1001] = m
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.LoadOrCreate("\x00system/unions", func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: "\x00system/unions", Attributes: map[string]any{}, Data: map[string]json.RawMessage{"unions": data}}
	})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := s.LoadOrCreate("cache-reader", func() *storage.Role { return user.Initial("cache-reader") })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}).Registry
	out, err := reg.Dispatch(&message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "cache", Operation: "getUnion", Data: map[string]any{"ids": []any{int64(1), int64(2), int64(99)}}})
	if err != nil || out.Response.Code != nil {
		t.Fatal("cache query", err, out.Response.Code)
	}
	result := out.Response.Data.(map[string]any)
	caches := result["caches"].([]any)
	failed := result["fail"].([]int64)
	if len(caches) != 2 || len(failed) != 1 || failed[0] != 99 {
		t.Fatal("cache result partition")
	}
	for _, raw := range caches {
		c := raw.(map[string]any)
		want := int64(8100)
		if c["uid"].(int64) == 1 {
			want = 8000
		}
		if c["leadership"].(int64) != want {
			t.Fatal("member batch dropped or misattributed power")
		}
	}
}
