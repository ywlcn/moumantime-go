package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTeamWestLandTaskWorldEntitlementReload(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(start+3600, 0) }
	a := &storage.Role{ID: 41, Account: "task-41", Attributes: map[string]any{}}
	a.Set(Key(2004, 8030), 1)
	w := &storage.Role{ID: 999, Account: "task-world"}
	s := TeamWestLandExploreState{Begin: start, Users: map[int64]*TeamWestLandUser{a.ID: {Account: a.Account, Team: 1, Score: 10}}, Teams: map[int64]*TeamWestLandExploreTeam{1: {Number: 1, Members: map[int64]string{a.ID: a.Account}, TotalScore: 20}}}
	if err := writePrivate(w, TeamWestLandWorldKey, s); err != nil {
		t.Fatal(err)
	}
	p, _ := e.activityProgress(a, 867)
	p.Tiers[1] = true
	saveActivityProgress(a, 867, p)
	e.projectGenericActivity(a, activityDefinitionByID(867), p)
	if Get(a, Key(21063, (867*10000+631*10)*10)) != 1 || Get(a, Key(21063, (867*10000+630*10)*10)) != 0 {
		t.Fatal("fund entitlement projection crossed")
	}
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3200, 3212}, true, false); err != nil {
		t.Fatal(err)
	}
	p, _ = e.activityProgress(a, 867)
	if !p.Claim[objectiveKey(3200, 1)] || p.Claim[objectiveKey(3212, 1)] {
		t.Fatal("individual purchase unlocked team fund", p.Claim)
	}
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3212}, true, false); !IsRefusal(err) {
		t.Fatal("unbought paid team reward", err)
	}
	p.Tiers[2] = true
	saveActivityProgress(a, 867, p)
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3212}, true, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(a)
	var reopened storage.Role
	json.Unmarshal(raw, &reopened)
	a = &reopened
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3200, 3212}, true, false); !IsRefusal(err) {
		t.Fatal("reload duplicate", err)
	}
	// Another real member's contribution is read fresh under the world lock.
	s.Teams[1].TotalScore = 60
	writePrivate(w, TeamWestLandWorldKey, s)
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3213}, true, false); err != nil {
		t.Fatal("fresh team contribution", err)
	}
	s.Teams[1].Members = map[int64]string{}
	writePrivate(w, TeamWestLandWorldKey, s)
	if _, err := e.TeamWestLandTaskClaim(w, a, []int64{3201}, true, false); !IsRefusal(err) {
		t.Fatal("former member", err)
	}
	// A prior-period world never leaks score into this period's objectives.
	s.Begin = start - 604800
	s.Teams[1].Members[a.ID] = a.Account
	s.Users[a.ID].Score = 9999
	writePrivate(w, TeamWestLandWorldKey, s)
	if err := e.TeamWestLandTaskProject(w, a); err != nil {
		t.Fatal(err)
	}
	p, _ = e.activityProgress(a, 867)
	if p.Progress[3200] != 0 {
		t.Fatal("stale world leaked score")
	}
}
