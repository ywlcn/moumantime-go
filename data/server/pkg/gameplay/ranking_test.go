package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPublicRankOmitsPlaceholderRoles(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	sentinel := &storage.Role{ID: 10233731851, Account: "major-entry-test-x", Attributes: map[string]any{}}
	sentinel.Set(24001, 9007199254740993)
	small := &storage.Role{ID: 39001, Account: "wonder-realtime-x", Attributes: map[string]any{}}
	small.Set(24001, 36210900)
	huge := &storage.Role{ID: 99421756111, Account: "major-helper-x", Attributes: map[string]any{}}
	huge.Set(24001, 100000)
	player := &storage.Role{ID: 13739192147, Account: "acc:real", Attributes: map[string]any{}}
	player.Set(24001, 341024881068)
	actor := &storage.Role{ID: 10000000011, Account: "acc:me", Attributes: map[string]any{}}
	actor.Set(24001, 275778)
	rank, err := e.RoleRank(actor, PublicRankRoles([]*storage.Role{sentinel, small, huge, player, actor}), 102, 10)
	if err != nil || len(rank.List) != 2 || rank.List[0].ID != player.ID || rank.List[0].Score != 341024881068 || rank.List[1].ID != actor.ID || rank.MyRank != 2 || rank.MyValue != 275778 {
		t.Fatalf("public rank %#v %v", rank, err)
	}
}

func TestRoleRankAndDailyVote(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	roles := []*storage.Role{}
	for _, id := range []int64{3, 2, 1, 4} {
		r := &storage.Role{ID: id, Attributes: map[string]any{}}
		r.Set(24001, 100)
		r.Set(1036, id)
		roles = append(roles, r)
	}
	roles[3].Set(24001, 0)
	actor := roles[0]
	actor.Set(Key(2004, 701), 1)
	rank, err := e.RoleRank(actor, roles, 102, 1)
	if err != nil || len(rank.List) != 1 || rank.List[0].ID != 1 || rank.MyRank != 3 || rank.MyValue != 100 {
		t.Fatalf("rank %#v %v", rank, err)
	}
	climb, err := e.RoleRank(actor, roles, 108, 4)
	if err != nil || climb.List[0].Score != 1 {
		t.Fatal("climb ordering", err)
	}
	if _, err = e.RankUpvote(actor, roles, 102); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(actor)
	actor = &storage.Role{}
	if err = json.Unmarshal(raw, actor); err != nil {
		t.Fatal(err)
	}
	if _, err = e.RankUpvote(actor, roles, 102); err == nil {
		t.Fatal("duplicate vote after reload")
	}
	if Get(actor, Key(13005, 101000)) != 10 || Get(actor, Key(1017, 102)) != 1 {
		t.Fatal("vote reward/state")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.RankUpvote(actor, roles, 102); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) != 20 {
		t.Fatal("daily vote reward")
	}
	if _, err = e.RankUpvote(actor, nil, 104); err == nil {
		t.Fatal("empty board paid reward")
	}
	if _, err = e.RoleRank(actor, roles, 403, 1); err == nil {
		t.Fatal("activity board bypassed event scope")
	}
}
