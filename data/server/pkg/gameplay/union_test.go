package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionConstructionRewardsAllTiersAndDailyReset(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	actor := &storage.Role{ID: 1, Account: "member", Attributes: map[string]any{}}
	shared := &storage.Role{ID: 2, Account: "shared", Attributes: map[string]any{}}
	actor.Set(Key(2004, 116), 1)
	g := &UnionData{ID: 1000001, Level: 1, Leader: 1, Day: (now.Unix() + 28800) / 86400, Members: map[int64]UnionMember{1: {ID: 1, Account: "member", Job: 1}}}
	registry := &UnionRegistry{NextID: g.ID, Guilds: map[int64]*UnionData{g.ID: g}}
	roles := map[string]*storage.Role{"member": actor, "shared": shared}
	e.projectUnion(actor, g)
	want := map[int64]int64{}
	for _, row := range cfg.Tables["UnionBuildReward"] {
		g.BuildValue = row.N("need_value")
		if err := writePrivate(shared, "unions", registry); err != nil {
			t.Fatal(err)
		}
		if _, err := e.UnionCommand(shared, roles, actor, "buildAward", nil); err != nil {
			t.Fatal(err)
		}
		for i, id := range row.A("award_item") {
			want[gameconfig.Number(id)] += gameconfig.Number(row.A("award_count")[i])
		}
		for id, count := range want {
			if Get(actor, Key(13005, id)) != count {
				t.Fatalf("reward %d: want %d got %d", id, count, Get(actor, Key(13005, id)))
			}
		}
		before, _ := json.Marshal(actor)
		if _, err := e.UnionCommand(shared, roles, actor, "buildAward", nil); err == nil {
			t.Fatal("duplicate construction claim accepted")
		}
		after, _ := json.Marshal(actor)
		if string(before) != string(after) {
			t.Fatal("refused reward changed role")
		}
	}
	now = now.Add(24 * time.Hour)
	e.UnionPersonalDaily(actor)
	for _, row := range cfg.Tables["UnionBuildReward"] {
		if Get(actor, Key(5051, row.N("tid"))) != 0 {
			t.Fatal("daily claim flag retained")
		}
	}
	if _, err := e.UnionCommand(shared, roles, actor, "buildAward", nil); err == nil {
		t.Fatal("yesterday construction rewarded again")
	}
}
