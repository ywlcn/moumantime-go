package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMonsterIndexedRewardMatchesAndRejectsStale(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	day := (now.Unix() + 28800) / 86400
	makeRole := func(id, score int64) *storage.Role {
		r := &storage.Role{ID: id, Account: "monster", Attributes: map[string]any{}}
		r.Set(Key(2004, 2001), 1)
		r.Set(2077, day)
		r.Set(3077, score)
		return r
	}
	actor := makeRole(20, 100)
	roles := []*storage.Role{makeRole(10, 100), actor, makeRole(30, 200), makeRole(40, 50)}
	legacy := makeRole(20, 100)
	want, err := e.MonsterRankAward(legacy, roles)
	if err != nil {
		t.Fatal(err)
	}
	d, score, err := e.MonsterRewardScope(actor)
	if err != nil {
		t.Fatal(err)
	}
	e.MonsterDaily(actor) // The transaction's Sync rollover must retain the score.
	got, err := e.MonsterRankAwardIndexed(actor, d, score, 2)
	if err != nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("award old=%v new=%v err=%v", want, got, err)
	}
	if _, err = e.MonsterRankAwardIndexed(actor, d, score, 2); !IsRefusal(err) {
		t.Fatalf("duplicate err=%v", err)
	}
	actor = makeRole(20, 101)
	if _, err = e.MonsterRankAwardIndexed(actor, d, score, 2); !IsRefusal(err) {
		t.Fatalf("changed score err=%v", err)
	}
	now = now.Add(24 * time.Hour)
	if _, err = e.MonsterRankAwardIndexed(makeRole(20, 100), d, score, 2); !IsRefusal(err) {
		t.Fatalf("changed day err=%v", err)
	}
}
