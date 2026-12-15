package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTeamPveStateNoticeRejectsChangedCombatMemberAndParty(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	week, _ := e.teamPveWeek()
	for _, change := range []string{"attempt", "last-battle", "member-state", "buff-selected", "new-party", "membership-revision", "new-week"} {
		t.Run(change, func(t *testing.T) {
			world := &storage.Role{Account: "\x00system/team-state-review", ID: 9000000000301, Attributes: map[string]any{}}
			actor := &storage.Role{Account: "state-member", ID: 1, Attributes: map[string]any{}, State: map[string]int64{"teamPve:membershipRevision": 2}}
			record := &teamPveRecord{Team: TeamPveTeam{TeamID: 10, Captain: 1, TeamState: 1, BuffOptions: []int64{11, 12}, Teammate: []TeamPveMember{{PlayerID: 1, State: 1}, {PlayerID: 2, State: 1}}}, Accounts: map[int64]string{1: actor.Account, 2: "state-other"}, Combat: &teamPveCombatState{Attempt: 1, LastBattle: 2000, BuffOptions: []int64{11, 12}, BuffDeadline: 1000}}
			l := teamPveLobby{Week: week, Membership: map[int64]int64{1: 10, 2: 10}, Teams: map[int64]*teamPveRecord{10: record}}
			if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
				t.Fatal(er)
			}
			result := map[string]any{"win": true, "marker": "committed-battle"}
			ended := []TeamPveMember{}
			data := map[string]any{"result": result, "teammateList": ended, "buffOptions": []int64{11, 12}, "team": &TeamPveTeam{TeamID: 10}}
			notice, er := e.TeamPveStateNotice(world, actor, 601555, data)
			if er != nil || notice == nil {
				t.Fatal("member notification absent", er)
			}
			got, er := e.RefreshTeamPveStateNotice(actor, world, notice)
			if er != nil || got == nil {
				t.Fatal("unchanged event must be delivered", got, er)
			}
			baseline := got.(map[string]any)
			if !reflect.DeepEqual(baseline["result"], result) || !reflect.DeepEqual(baseline["teammateList"], ended) || baseline["team"].(*TeamPveTeam).TeamID != 10 {
				t.Fatal("battle identity or result changed", baseline)
			}
			switch change {
			case "attempt":
				record.Combat.Attempt++
			case "last-battle":
				record.Combat.LastBattle++
			case "member-state":
				record.Team.Teammate[1].State = 3
			case "buff-selected":
				record.Combat.BuffSelected = 11
				record.Team.BuffOptions = nil
			case "new-party":
				l.Membership[actor.ID] = 20
				l.Teams[20] = &teamPveRecord{Team: TeamPveTeam{TeamID: 20, Captain: actor.ID}, Accounts: map[int64]string{actor.ID: actor.Account}}
			case "membership-revision":
				actor.State["teamPve:membershipRevision"]++
			case "new-week":
				l.Week--
			}
			if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
				t.Fatal(er)
			}
			got, er = e.RefreshTeamPveStateNotice(actor, world, notice)
			if er != nil {
				t.Fatal(er)
			}
			if change == "member-state" || change == "buff-selected" {
				if got == nil {
					t.Fatal("latest battle result was swallowed", change)
				}
				current := got.(map[string]any)
				if !reflect.DeepEqual(current["result"], result) || !reflect.DeepEqual(current["teammateList"], ended) {
					t.Fatal("battle result overwritten", current)
				}
				if change == "member-state" && current["team"].(*TeamPveTeam).Teammate[1].State != 3 {
					t.Fatal("current member state lost", current)
				}
				if change == "buff-selected" && len(current["buffOptions"].([]int64)) != 0 {
					t.Fatal("old options would reset selected buff cache", current)
				}
				if len(data["buffOptions"].([]int64)) != 2 {
					t.Fatal("refresh mutated queued source data")
				}
			} else if got != nil {
				t.Fatal("stale state survived", got)
			}
		})
	}
	t.Run("applicants-do-not-receive-member-state", func(t *testing.T) {
		world := &storage.Role{Account: "\x00system/team-state-applicant", ID: 9000000000301, Attributes: map[string]any{}}
		actor := &storage.Role{Account: "state-applicant", ID: 3, Attributes: map[string]any{}}
		l := teamPveLobby{Week: week, Membership: map[int64]int64{1: 10}, Teams: map[int64]*teamPveRecord{10: {Team: TeamPveTeam{TeamID: 10, Captain: 1}, Accounts: map[int64]string{1: "captain"}, Applications: map[int64]TeamPveApplication{3: {PlayerID: 3}}, ApplicantAccounts: map[int64]string{3: actor.Account}}}}
		if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
			t.Fatal(er)
		}
		if notice, er := e.TeamPveStateNotice(world, actor, 601554, map[string]any{"teamState": 1}); er != nil || notice != nil {
			t.Fatal("applicant received members-only event", notice, er)
		}
	})
}

func TestTeamPveVoteNoticeTracksVoteStateWithoutDroppingForMemberState(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	week, _ := e.teamPveWeek()
	for _, change := range []string{"member-state", "deadline", "selection", "new-storey", "new-party"} {
		t.Run(change, func(t *testing.T) {
			world := &storage.Role{Account: "\x00system/team-vote-review", ID: 9000000000301, Attributes: map[string]any{}}
			actor := &storage.Role{Account: "vote-member", ID: 1, Attributes: map[string]any{}, State: map[string]int64{"teamPve:membershipRevision": 2}}
			record := &teamPveRecord{Team: TeamPveTeam{TeamID: 10, Captain: 1, TeamState: 1, Storey: 1, Teammate: []TeamPveMember{{PlayerID: 1, State: 1}, {PlayerID: 2, State: 1}}}, Accounts: map[int64]string{1: actor.Account, 2: "vote-other"}, Combat: &teamPveCombatState{BuffOptions: []int64{11, 12}, BuffDeadline: 1000}}
			l := teamPveLobby{Week: week, Membership: map[int64]int64{1: 10, 2: 10}, Teams: map[int64]*teamPveRecord{10: record}}
			if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
				t.Fatal(er)
			}
			data := map[string]any{"storey": int64(1), "choiceDeadline": int64(1000), "selected": []any{}}
			notice, er := e.TeamPveStateNotice(world, actor, 601556, data)
			if er != nil || notice == nil {
				t.Fatal(er)
			}
			if got, er := e.RefreshTeamPveStateNotice(actor, world, notice); er != nil || !reflect.DeepEqual(got, data) {
				t.Fatal("current vote absent", got, er)
			}
			switch change {
			case "member-state":
				record.Team.Teammate[1].State = 3
			case "deadline":
				record.Combat.BuffDeadline++
			case "selection":
				record.Combat.BuffSelected = 11
			case "new-storey":
				record.Team.Storey++
			case "new-party":
				l.Membership[actor.ID] = 20
			}
			if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
				t.Fatal(er)
			}
			got, er := e.RefreshTeamPveStateNotice(actor, world, notice)
			if er != nil {
				t.Fatal(er)
			}
			if change == "member-state" {
				if !reflect.DeepEqual(got, data) {
					t.Fatal("unrelated member change swallowed needed vote deadline", got)
				}
			} else if got != nil {
				t.Fatal("stale vote survived", change, got)
			}
		})
	}
}

func TestTeamPveNoticeRejectsStaleCaptainAndApplication(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	week, _ := e.teamPveWeek()
	world := &storage.Role{ID: 9000000000301, Account: "\x00system/team-notice-review", Attributes: map[string]any{}}
	a := &storage.Role{ID: 1, Account: "captain-a", Attributes: map[string]any{}, State: map[string]int64{"teamPve:membershipRevision": 1}}
	b := &storage.Role{ID: 2, Account: "captain-b", Attributes: map[string]any{}, State: map[string]int64{"teamPve:membershipRevision": 1}}
	c := &storage.Role{ID: 3, Account: "member-c", Attributes: map[string]any{}, State: map[string]int64{"teamPve:membershipRevision": 1}}
	roles := map[string]*storage.Role{world.Account: world, a.Account: a, b.Account: b, c.Account: c}
	t.Run("captain-update-cannot-reset-later-member-state", func(t *testing.T) {
		before := &TeamPveTeam{TeamID: 10, Captain: a.ID, TeamState: 1, OpTime: 1000, Teammate: []TeamPveMember{{PlayerID: 1, State: 3}, {PlayerID: 2, State: 1}, {PlayerID: 3, State: 1}}}
		l := teamPveLobby{Week: week, Membership: map[int64]int64{1: 10, 2: 10, 3: 10}, Teams: map[int64]*teamPveRecord{
			10: {Team: TeamPveTeam{TeamID: 10, Captain: b.ID, TeamState: 1, OpTime: 2000, Teammate: []TeamPveMember{{PlayerID: 1, State: 1}, {PlayerID: 2, State: 1}, {PlayerID: 3, State: 1}}}, Accounts: map[int64]string{1: a.Account, 2: b.Account, 3: c.Account}},
		}}
		if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
			t.Fatal(er)
		}
		notices, er := e.TeamPveCommandNotices(world, b, roles, before, "teamTakeOver", nil)
		if er != nil || len(notices) != 3 {
			t.Fatal("captain notices", notices, er)
		}
		var notice *TeamPveNoticePush
		for _, p := range notices {
			if p.Audience == a.ID {
				notice = p
			}
		}
		if notice == nil || notice.Kind != 601553 {
			t.Fatal("captain notification absent")
		}
		if data, er := e.RefreshTeamPveNotice(a, world, notice); er != nil || data == nil {
			t.Fatal("current takeover must be delivered", data, er)
		}
		// The current captain/opTime remain unchanged: a different member steps
		// out after takeover. The client applies 553 by resetting every active
		// member to state 1, so the old event cannot follow the newer 551 view.
		l.Teams[10].Team.Teammate[2].State = 3
		if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
			t.Fatal(er)
		}
		if data, er := e.RefreshTeamPveNotice(a, world, notice); er != nil || data != nil {
			t.Fatal("old captain notification overwrote later member state", data, er)
		}
	})
	t.Run("application-invalidated-by-joining-another-party", func(t *testing.T) {
		l := teamPveLobby{Week: week, Membership: map[int64]int64{1: 10}, Teams: map[int64]*teamPveRecord{
			10: {Team: TeamPveTeam{TeamID: 10, Captain: a.ID, Teammate: []TeamPveMember{{PlayerID: 1}}}, Accounts: map[int64]string{1: a.Account}, Applications: map[int64]TeamPveApplication{3: {PlayerID: 3, AppliedTime: 1000}}, ApplicantAccounts: map[int64]string{3: c.Account}},
		}}
		if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
			t.Fatal(er)
		}
		notices, er := e.TeamPveCommandNotices(world, c, roles, nil, "teamJoin", gameconfig.Row{"teamId": 10})
		if er != nil || len(notices) != 1 || notices[0].Audience != a.ID || notices[0].Type != 4 {
			t.Fatal("application recipient", notices, er)
		}
		if data, er := e.RefreshTeamPveNotice(a, world, notices[0]); er != nil || data == nil {
			t.Fatal("pending application must be delivered", data, er)
		}
		l.Membership[c.ID] = 20
		l.Teams[20] = &teamPveRecord{Team: TeamPveTeam{TeamID: 20, Captain: c.ID, Teammate: []TeamPveMember{{PlayerID: c.ID}}}, Accounts: map[int64]string{c.ID: c.Account}}
		// Its old application intentionally remains in team 10's stored map,
		// just as it does until that team's next application cleanup.
		if er := writePrivate(world, TeamPveLobbyKey, l); er != nil {
			t.Fatal(er)
		}
		if data, er := e.RefreshTeamPveNotice(a, world, notices[0]); er != nil || data != nil {
			t.Fatal("invalid old application still lights red dot", data, er)
		}
	})
}
