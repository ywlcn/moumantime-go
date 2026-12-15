package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLycheeFoundationRealGuildCapacityServerAndLateMembership(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.FixedZone("UTC+8", 28800)).Unix()
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	start, round, times := e.lycheeCalendar()
	if round < 1 || round > 4 || len(times) != 4 {
		t.Fatal(round, times)
	}
	world := &storage.Role{Attributes: map[string]any{}}
	unions := &storage.Role{Attributes: map[string]any{}}
	registry := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	roles := []*storage.Role{}
	for i := int64(1); i <= 9; i++ {
		r := &storage.Role{ID: i, Attributes: map[string]any{}}
		r.Set(1061, 1)
		r.Set(Key(2004, 6140), true)
		r.Set(1052, i+100)
		if i == 8 {
			r.Set(1061, 2)
		}
		joined := start - 86400
		if i == 9 {
			joined = start + e.Config.Constants.N("LYCHEE_SIGNUP_TIME") + 1
		}
		registry.Guilds[i+100] = &UnionData{ID: i + 100, Created: start - 172800, Leader: i, Members: map[int64]UnionMember{i: {ID: i, Joined: joined, Job: 1}}}
		roles = append(roles, r)
	}
	if err = writePrivate(unions, "unions", registry); err != nil {
		t.Fatal(err)
	}
	first, err := e.LycheeBaseData(world, unions, roles[0], roles)
	if err != nil || !first.HasQualification || first.UnionID != 101 || first.GroupIndex != 1 || first.Pos != 1 {
		t.Fatal(first, err)
	}
	seventh, err := e.LycheeBaseData(world, unions, roles[6], roles)
	if err != nil || !seventh.HasQualification || seventh.GroupIndex != 2 {
		t.Fatal("seventh actual guild", seventh, err)
	}
	late, err := e.LycheeBaseData(world, unions, roles[8], roles)
	if err != nil || late.HasQualification {
		t.Fatal("late member falsely qualified", late, err)
	}
	ledger, err := ReadLycheeWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Servers[1].Entrants) != 7 || ledger.Servers[1].Entrants[108] != nil {
		t.Fatal("invented or foreign guild entered")
	}
	before := len(ledger.Servers[1].Entrants)
	for i := 0; i < 10; i++ {
		if _, err = e.LycheeBaseData(world, unions, roles[0], roles); err != nil {
			t.Fatal(err)
		}
	}
	ledger, _ = ReadLycheeWorld(world)
	if len(ledger.Servers[1].Entrants) != before {
		t.Fatal("repeat base created participants")
	}
	outsider := &storage.Role{ID: 999, Attributes: map[string]any{}}
	outsider.Set(1061, 1)
	outsider.Set(Key(2004, 6140), true)
	none, err := e.LycheeBaseData(world, unions, outsider, roles)
	if err != nil || none.HasQualification || none.UnionID != 0 {
		t.Fatal("fabricated outsider guild", none, err)
	}
	// The configured Saturday-Sunday-Monday activity is one original week window.
	var saturdayStart int64
	for i := 0; i < 3; i++ {
		now = time.Date(2026, 10, 24+i, 12, 0, 0, 0, time.FixedZone("UTC+8", 28800)).Unix()
		s, r, ts := e.lycheeCalendar()
		current := s + (r-1)*7*86400
		if i == 0 {
			saturdayStart = current
		} else if current != saturdayStart {
			t.Fatal("Monday moved to future activity", current, saturdayStart)
		}
		if len(ts) != 4 {
			t.Fatal(ts)
		}
	}
}
