package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestTeamWestLandActualDrainRefreshesPrivateMarker(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := int64(1792400000)
	e := &gameplay.Engine{Now: func() time.Time { return time.Unix(now, 0) }}
	c := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	account, world := "private-member-account", "private-world-account"
	_, err = s.Transaction(account, func() *storage.Role { return &storage.Role{ID: 2, Account: account, Attributes: map[string]any{}} }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8030), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	state := gameplay.TeamWestLandExploreState{Begin: now - 10, Users: map[int64]*gameplay.TeamWestLandUser{2: {Account: account, Team: 12}}, Teams: map[int64]*gameplay.TeamWestLandExploreTeam{12: {Number: 12, Leader: 2, Name: "当前队伍", Members: map[int64]string{2: account}}}}
	rules := gameplay.TeamWestLandMarkRules{Begin: state.Begin, End: now + 100}
	save := func() {
		t.Helper()
		_, er := s.Transaction(world, func() *storage.Role { return &storage.Role{ID: 999, Account: world} }, func(r *storage.Role) error {
			b, er := json.Marshal(state)
			bound, _ := json.Marshal(rules)
			r.Data = map[string]json.RawMessage{gameplay.TeamWestLandWorldKey: b, gameplay.TeamWestLandRulesKey: bound}
			return er
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	save()
	session := &message.Session{Account: account, RoleID: 2, Authenticated: true}
	c.Enqueue(account, proto.Push{OpCode: 2770013, Data: &gameplay.TeamWestLandTeamPush{World: world, Begin: state.Begin, Team: 11, Kind: 1}})
	pushes := c.Drain(session)
	if len(pushes) != 1 {
		t.Fatal("missing resolved notification", pushes)
	}
	row := pushes[0].Data.(map[string]any)
	if row["changeType"] != int64(0) || row["teamData"].(map[string]any)["teamNo"] != int64(12) {
		t.Fatal("old kick replaced latest team", row)
	}
	wire, err := json.Marshal(pushes)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{account, world, "World", "Account"} {
		if strings.Contains(string(wire), secret) {
			t.Fatal("private metadata leaked", secret)
		}
	}
	state.Users[2].Team = 0
	delete(state.Teams, 12)
	save()
	c.Enqueue(account, proto.Push{OpCode: 2770013, Data: &gameplay.TeamWestLandTeamPush{World: world, Begin: state.Begin, Team: 12, Kind: 3}})
	pushes = c.Drain(session)
	if len(pushes) != 1 {
		t.Fatal(pushes)
	}
	row = pushes[0].Data.(map[string]any)
	if row["changeType"] != int64(2) || row["teamData"] != nil {
		t.Fatal("old join resurrected team", row)
	}
	c.Enqueue(account, proto.Push{OpCode: 2770013, Data: &gameplay.TeamWestLandTeamPush{World: world, Begin: state.Begin - 1, Team: 12, Kind: 3}})
	if pushes = c.Drain(session); len(pushes) != 0 {
		t.Fatal("previous activity period survived", pushes)
	}
	for _, mode := range []string{"ended", "rebound", "unbound", "locked"} {
		t.Run(mode, func(t *testing.T) {
			savedRules, savedNow := rules, now
			switch mode {
			case "ended":
				now = rules.End
			case "rebound":
				rules.Begin++
			case "unbound":
				rules = gameplay.TeamWestLandMarkRules{}
			case "locked":
				_, err = s.Transaction(account, nil, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8030), 0); return nil })
				if err != nil {
					t.Fatal(err)
				}
			}
			save()
			before, err := s.LoadOrCreate(world, nil)
			if err != nil {
				t.Fatal(err)
			}
			beforeJSON, _ := json.Marshal(before)
			c.Enqueue(account, proto.Push{OpCode: 2770013, Data: &gameplay.TeamWestLandTeamPush{World: world, Begin: state.Begin, Team: 12, Kind: 3}})
			if got := c.Drain(session); len(got) != 0 {
				t.Fatal("obsolete period delivered", got)
			}
			after, err := s.LoadOrCreate(world, nil)
			if err != nil {
				t.Fatal(err)
			}
			afterJSON, _ := json.Marshal(after)
			if string(beforeJSON) != string(afterJSON) {
				t.Fatal("discard changed world")
			}
			rules, now = savedRules, savedNow
			save()
		})
	}
}
