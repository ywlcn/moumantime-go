package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionRankMembershipTiesAndDailyVotes(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	a := &storage.Role{ID: 1, Account: "a", Attributes: map[string]any{}}
	b := &storage.Role{ID: 2, Account: "b", Attributes: map[string]any{}}
	outsider := &storage.Role{ID: 3, Account: "outsider", Attributes: map[string]any{}}
	a.Set(62099, 100)
	b.Set(62099, 100)
	outsider.Set(62099, 1000000)
	outsider.Set(1052, 10)
	shared := &storage.Role{Attributes: map[string]any{}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Members: map[int64]UnionMember{1: {ID: 1, Account: "a"}}}, 20: {ID: 20, Members: map[int64]UnionMember{2: {ID: 2, Account: "b"}}}}}
	if err = writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	roles := []*storage.Role{a, b, outsider}
	r, err := e.UnionRank(b, shared, roles, 1)
	if err != nil || len(r.List) != 1 || r.List[0].ID != 10 || r.List[0].Score != 100 || r.MyRank != 2 || r.MyValue != 100 {
		t.Fatalf("rank membership/ties/truncation: %+v %v", r, err)
	}
	if _, err = e.UnionRankUpvote(a, shared, roles); err != nil {
		t.Fatal(err)
	}
	if _, err = e.UnionRankUpvote(a, shared, roles); err == nil {
		t.Fatal("duplicate vote rewarded")
	}
	if Get(a, Key(13005, 101000)) != 10 {
		t.Fatal("incorrect vote reward")
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.UnionRankUpvote(a, shared, roles); err != nil {
		t.Fatal(err)
	}
	if Get(a, Key(13005, 101000)) != 20 {
		t.Fatal("daily vote did not reset")
	}
}
