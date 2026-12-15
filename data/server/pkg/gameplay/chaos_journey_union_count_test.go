package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestChaosJourneyUnionRegionCountMembershipLease(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	actor := teamPveTestRole(t, e, 11, "union-count-a")
	actor.Set(Key(2004, 8022), 1)
	world := &storage.Role{ID: 99, Account: "union-count-world", Attributes: map[string]any{}}
	index := &storage.Role{ID: 98, Account: "union-count-index", Attributes: map[string]any{}}
	p, _, _ := e.activityPeriod()
	u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Members: map[int64]UnionMember{11: {ID: 11, Account: actor.Account}, 12: {ID: 12, Account: "peer"}}}}}
	if err := writePrivate(world, "unions", u); err != nil {
		t.Fatal(err)
	}
	book := &ChaosJourneyPresence{Period: p, Players: map[int64]ChaosJourneyPresencePlayer{11: {Region: 1, Seen: e.Sec()}, 12: {Region: 7, Seen: e.Sec()}, 13: {Region: 7, Seen: e.Sec()}}}
	if err := writePrivate(index, chaosJourneyPresenceKey, book); err != nil {
		t.Fatal(err)
	}
	rows, err := e.ChaosJourneyUnionRegionCount(world, index, actor, 818)
	if err != nil {
		t.Fatal(err)
	}
	list := rows.([]any)
	if len(list) != 7 || list[0].(map[string]any)["count"] != int64(1) || list[6].(map[string]any)["count"] != int64(1) {
		t.Fatal(rows)
	}
	delete(u.Guilds[1].Members, 12)
	writePrivate(world, "unions", u)
	rows, err = e.ChaosJourneyUnionRegionCount(world, index, actor, 818)
	if err != nil {
		t.Fatal(err)
	}
	if rows.([]any)[6].(map[string]any)["count"] != int64(0) {
		t.Fatal("departed member counted")
	}
	now = now.Add(time.Duration(ChaosJourneyPresenceLease) * time.Second)
	rows, err = e.ChaosJourneyUnionRegionCount(world, index, actor, 818)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows.([]any) {
		if row.(map[string]any)["count"] != int64(0) {
			t.Fatal("expired counted")
		}
	}
	if _, err = e.ChaosJourneyUnionRegionCount(world, index, actor, 817); !IsRefusal(err) {
		t.Fatal("other activity accepted")
	}
	delete(u.Guilds[1].Members, 11)
	writePrivate(world, "unions", u)
	if _, err = e.ChaosJourneyUnionRegionCount(world, index, actor, 818); !IsRefusal(err) {
		t.Fatal("unaffiliated role accepted")
	}
}
