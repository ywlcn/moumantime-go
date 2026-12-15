package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
)

func TestTeamWestLandNotificationRefreshDoesNotRestoreOldTeam(t *testing.T) {
	e := teamPveTestEngine(t)
	actor := &storage.Role{ID: 2, Account: "member", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8030), 1)
	world := &storage.Role{ID: 999, Account: "world"}
	if err := writePrivate(world, TeamWestLandRulesKey, TeamWestLandMarkRules{Begin: e.Sec() - 10, End: e.Sec() + 100}); err != nil {
		t.Fatal(err)
	}
	p := TeamWestLandExploreState{Begin: e.Sec() - 10, Users: map[int64]*TeamWestLandUser{2: {Account: "member", Team: 12}}, Teams: map[int64]*TeamWestLandExploreTeam{12: {Number: 12, Leader: 2, Name: "新队", Members: map[int64]string{2: "member"}}, 11: {Number: 11, Leader: 1, Name: "旧队", Applicants: map[int64]string{}}}}
	if err := writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		t.Fatal(err)
	}
	notice := &TeamWestLandTeamPush{World: "world", Begin: p.Begin, Team: 11, Kind: 1}
	result, err := e.RefreshTeamWestLandTeamPush(actor, world, notice)
	if err != nil {
		t.Fatal(err)
	}
	row := result.(map[string]any)
	if row["changeType"] != int64(0) || row["teamData"].(map[string]any)["teamNo"] != int64(12) {
		t.Fatal("stale kick destroyed newer team", result)
	}
	p.Users[2].Team = 0
	delete(p.Teams, 12)
	if err = writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		t.Fatal(err)
	}
	notice.Kind = 3
	result, err = e.RefreshTeamWestLandTeamPush(actor, world, notice)
	if err != nil || result.(map[string]any)["changeType"] != int64(2) || result.(map[string]any)["teamData"] != nil {
		t.Fatal("stale join restored removed team", err, result)
	}
	p.Teams[11].Applicants[2] = "member"
	if err = writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		t.Fatal(err)
	}
	notice.Kind = 6
	result, err = e.RefreshTeamWestLandTeamPush(actor, world, notice)
	if err != nil || result != nil {
		t.Fatal("old reject removed renewed application", err, result)
	}
	notice.Begin--
	result, err = e.RefreshTeamWestLandTeamPush(actor, world, notice)
	if err != nil || result != nil {
		t.Fatal("old period notice survived", err, result)
	}
	b, _ := json.Marshal(notice)
	if string(b) != "{}" {
		t.Fatal("private push metadata could leak", string(b))
	}
}
