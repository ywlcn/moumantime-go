package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
)

func TestTeamWestLandLogsPrivateReadOnly(t *testing.T) {
	e := teamPveTestEngine(t)
	a := &storage.Role{ID: 11, Account: "west-log-reader", Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	a.Set(Key(2004, 8030), 1)
	rules := TeamWestLandMarkRules{Begin: e.Sec() - 100, End: e.Sec() + 100}
	result, err := e.TeamWestLandLogList(a, rules, 867, 100)
	if err != nil || len(result.(map[string]any)["logs"].([]TeamWestLandLog)) != 0 {
		t.Fatal(result, err)
	}
	p := TeamWestLandLogs{Account: a.Account, RoleID: a.ID, Begin: rules.Begin, Logs: []TeamWestLandLog{{LogType: 5, UserID: 11, ChapterID: 1, EventID: 51}, {LogType: 6, UserID: 11, ChapterID: 1, Reward: `{"ids":[10000113005],"counts":[7]}`}}}
	if err = writePrivate(a, TeamWestLandLogsKey, p); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(a)
	result, err = e.TeamWestLandLogList(a, rules, 867, 100)
	if err != nil {
		t.Fatal(err)
	}
	rows := result.(map[string]any)["logs"].([]TeamWestLandLog)
	if len(rows) != 2 || rows[0].LogType != 6 || rows[1].LogType != 5 {
		t.Fatal(rows)
	}
	after, _ := json.Marshal(a)
	if string(before) != string(after) {
		t.Fatal("query mutated actor")
	}
	if path := os.Getenv("TEAM_WEST_LAND_LOG_FIXTURE_OUT"); path != "" {
		b, _ := json.Marshal(result)
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	limited, err := e.TeamWestLandLogList(a, rules, 867, 1)
	if err != nil || len(limited.(map[string]any)["logs"].([]TeamWestLandLog)) != 1 {
		t.Fatal(limited, err)
	}
	for _, limit := range []int64{0, -1, 1001} {
		if _, err = e.TeamWestLandLogList(a, rules, 867, limit); !IsRefusal(err) {
			t.Fatal("limit", limit, err)
		}
	}
	p.Begin--
	_ = writePrivate(a, TeamWestLandLogsKey, p)
	result, err = e.TeamWestLandLogList(a, rules, 867, 100)
	if err != nil || len(result.(map[string]any)["logs"].([]TeamWestLandLog)) != 0 {
		t.Fatal("old period leaked", result, err)
	}
	p.Begin = rules.Begin
	p.Account = "other"
	_ = writePrivate(a, TeamWestLandLogsKey, p)
	if _, err = e.TeamWestLandLogList(a, rules, 867, 100); !IsRefusal(err) {
		t.Fatal("owner", err)
	}
	p.Account = a.Account
	p.Logs[1].Reward = `{"ids":[1],"counts":[]}`
	_ = writePrivate(a, TeamWestLandLogsKey, p)
	if _, err = e.TeamWestLandLogList(a, rules, 867, 100); !IsRefusal(err) {
		t.Fatal("reward", err)
	}
}
