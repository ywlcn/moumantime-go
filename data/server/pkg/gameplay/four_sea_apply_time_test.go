package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFourSeaApplyTimeLifecycle(t *testing.T) {
	const prefix = "fourSea-apply-time"
	e, rules, initial := fourSeaTeamFixture(t, prefix)
	now := int64(1792400000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	rules.Begin, rules.TeamEnd, rules.End = now-100, now+1000, now+2000
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { st.Close() }()
	call := func(id int64, op string, args gameconfig.Row) any {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = int64(866)
		var out any
		_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var err error
			out, _, err = e.FourSeaTeamCommand(rs[prefix+"/world"], rs[fmt.Sprintf("%s/member-%d", prefix, id)], rs, rules, op, args)
			return err
		})
		if err != nil {
			t.Fatal(op, err)
		}
		return out
	}
	create := func(id int64) int64 {
		return call(id, "teamCreate", gameconfig.Row{"teamName": "队伍"}).(map[string]any)["teamInfo"].(map[string]any)["teamId"].(int64)
	}
	first, second := create(1), create(4)
	call(2, "joinTeam", gameconfig.Row{"teamId": first})
	firstTime := now * 1000
	now += 5
	call(2, "joinTeam", gameconfig.Row{"teamId": second})
	secondTime := now * 1000
	now += 5
	call(2, "joinTeam", gameconfig.Row{"teamId": first})
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	row := func(team int64) map[string]any {
		return call(1, "teamInfo", gameconfig.Row{"teamId": team}).(map[string]any)["teamInfo"].(map[string]any)["applyList"].([]any)[0].(map[string]any)
	}
	if row(first)["applyTime"] != firstTime || row(second)["applyTime"] != secondTime {
		t.Fatal("application times changed after duplicate or reopen")
	}
	fixture, err := os.ReadFile("../../testdata/four-sea-apply-time.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	json.Unmarshal(fixture, &expected)
	raw, _ := json.Marshal(row(first))
	json.Unmarshal(raw, &actual)
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("native fixture mismatch: %s", raw)
	}
	call(2, "teamApplyCancel", gameconfig.Row{"teamId": first})
	now += 5
	call(2, "joinTeam", gameconfig.Row{"teamId": first})
	if row(first)["applyTime"] != now*1000 {
		t.Fatal("reapplication did not get new time")
	}
	call(1, "teamApplyAgree", gameconfig.Row{"playerId": int64(2)})
	w, err := st.LoadOrCreate(prefix+"/world", initial[prefix+"/world"])
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[FourSeaTeamState](w, FourSeaTeamKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, team := range p.Teams {
		if team.AppliedAt[2] != 0 || team.Applicants[2] {
			t.Fatal("approval left competing application timestamp")
		}
	}
	call(3, "joinTeam", gameconfig.Row{"teamId": second})
	call(4, "teamApplyRefused", nil)
	w, _ = st.LoadOrCreate(prefix+"/world", initial[prefix+"/world"])
	p, _ = readPrivate[FourSeaTeamState](w, FourSeaTeamKey)
	if len(p.Teams[second].AppliedAt) != 0 {
		t.Fatal("reject-all retained application times")
	}
	p.Teams[second].Applicants[3] = true
	if fourSeaTeamApplicantView(&p, p.Teams[second], 3)["applyTime"] != int64(0) {
		t.Fatal("invented legacy timestamp")
	}
}
