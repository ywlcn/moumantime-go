package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampPeakConfiguredGroup(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range []int64{1, 9} {
		t.Run(string(rune('0'+group)), func(t *testing.T) {
			identity := serveridentity.Config{}
			if group == 9 {
				identity, err = serveridentity.New(7, 9, []int64{7, 8})
				if err != nil {
					t.Fatal(err)
				}
			}
			now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
			e := &Engine{Config: cfg, Identity: identity, Now: func() time.Time { return now }}
			start, _, _ := e.activityPeriod()
			actor := &storage.Role{ID: 2001, Account: "peak-identity", Attributes: map[string]any{}}
			world := &storage.Role{ID: 2002, Account: "peak-identity-world", Attributes: map[string]any{}}
			actor.Set(Key(2004, 1034), true)
			actor.Set(1061, e.ServerID())
			actor.Set(Key(2021, 1), 101)
			actor.Set(Key(55099, 1), 10000)
			actor.Set(5001, 1)
			if err := writePrivate(world, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: actor.Account}}}}}); err != nil {
				t.Fatal(err)
			}
			v, err := e.SixCampPeakActivityGroup(world, actor)
			if err != nil {
				t.Fatal(err)
			}
			if v.(map[string]any)["groupId"] != int64(0) {
				t.Fatal("prematch group must remain zero")
			}
			now = time.Unix(start+2*86400, 0)
			v, err = e.SixCampPeakActivityGroup(world, actor)
			if err != nil {
				t.Fatal(err)
			}
			out := v.(map[string]any)
			if out["groupId"] != group || !reflect.DeepEqual(out["serverList"], e.ServerList()) {
				t.Fatalf("identity: %#v", out)
			}
			st, err := readPrivate[*SixCampPeakWorld](world, "six-camp-peak:world")
			if err != nil || st.Candidates[0].ServerID != e.ServerID() {
				t.Fatalf("roster: %+v %v", st, err)
			}
			actor.Set(1061, 99)
			if _, err := e.SixCampPeakActivityGroup(world, actor); err != nil {
				t.Fatal(err)
			}
			frozen, _ := readPrivate[*SixCampPeakWorld](world, "six-camp-peak:world")
			if frozen.Candidates[0].ServerID != st.Candidates[0].ServerID {
				t.Fatal("frozen server changed")
			}
			args := gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": group}
			for _, op := range []string{"enter", "ping"} {
				v, err := e.SixCampPeakMapCommand(world, actor, nil, op, args)
				if err != nil {
					t.Fatalf("%s: %v", op, err)
				}
				if op == "enter" && v.(map[string]any)["groupId"] != group {
					t.Fatalf("map group: %#v", v)
				}
			}
			v, err = e.SixCampPeakGroupList(world, actor, nil, args)
			if err != nil || v.(map[string]any)["groupId"] != group {
				t.Fatalf("group list: %#v %v", v, err)
			}
			if _, err := e.SixCampPeakRecordData(world, actor, args); err != nil {
				t.Fatal(err)
			}
			v, err = e.SixCampPeakGroupScore(world, actor, gameconfig.Row{"activityId": 815, "unionId": 3001})
			if err != nil {
				t.Fatal(err)
			}
			if v.(map[string]any)["groupScoreInfoList"].([]any)[0].(map[string]any)["groupId"] != group {
				t.Fatal("score group")
			}
			args["groupId"] = group + 1
			for _, op := range []string{"enter", "ping", "getGroupList"} {
				if _, err := e.SixCampPeakMapCommand(world, actor, nil, op, args); !IsRefusal(err) {
					t.Fatalf("wrong group %s: %v", op, err)
				}
			}
			if _, err := e.SixCampPeakGroupList(world, actor, nil, args); !IsRefusal(err) {
				t.Fatal("group list accepted foreign group", err)
			}
			if _, err := e.SixCampPeakRecordData(world, actor, args); !IsRefusal(err) {
				t.Fatal("record accepted foreign group", err)
			}
		})
	}
}
