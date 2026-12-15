package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestHorseActivityThreeRoundsAndRestart(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	r.Set(Key(2004, 8006), 1)
	id, _, _ := e.horseActivityWeek()
	args := map[string]int64{"activityId": id}
	if _, _, err := e.HorseActivity(r, "beginMatch", args); err == nil {
		t.Fatal("locked activity matched")
	}
	if Get(r, Key(13005, 168002)) != 0 {
		t.Fatal("locked activity granted daily tickets")
	}
	r.Set(Key(2004, 8008), 1)
	_, push, err := e.HorseActivity(r, "beginMatch", args)
	if err != nil || len(push) != 1 {
		t.Fatal("match missing", err)
	}
	m := push[0].Data.(*HorseMatch)
	args["matchId"] = m.ID
	if m.Multi != -1 || Get(r, Key(13005, 168002)) != 2 {
		t.Fatal("activity mode/cost")
	}
	if _, _, err = e.HorseActivity(r, "beginMatch", args); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 168002)) != 2 {
		t.Fatal("duplicate match charged")
	}
	for round := int64(0); round < 3; round++ {
		args["roundIndex"] = round
		args["horseTypeTid"] = round + 1
		for _, op := range []string{"selectHorse", "aiSelectHorse", "startRound"} {
			if _, _, err = e.HorseCommand(r, op, args); err != nil {
				t.Fatal(op, err)
			}
		}
		now = now.Add(10 * time.Second)
		if _, _, err = e.HorseActivity(r, "useVipRefresh", args); err != nil {
			t.Fatal(err)
		}
		if _, _, err = e.HorseActivity(r, "useVipRefresh", args); err == nil {
			t.Fatal("duplicate refresh")
		}
		now = now.Add(60 * time.Second)
		if _, _, err = e.HorseCommand(r, "endRaceGame", args); err != nil {
			t.Fatal(err)
		}
		if _, _, err = e.HorseActivity(r, "getMatchReward", args); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(r)
		r = &storage.Role{}
		if err = json.Unmarshal(raw, r); err != nil {
			t.Fatal(err)
		}
	}
	coins, exp := Get(r, Key(13005, 168001)), Get(r, 5302)
	if coins < 80 || exp < 80 || Get(r, 14302) != 1 || state(r)["horse:activity-score"] == 0 {
		t.Fatal("activity settlement incomplete")
	}
	if _, _, err = e.HorseActivity(r, "getMatchReward", args); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 168001)) != coins || Get(r, 5302) != exp {
		t.Fatal("duplicate activity reward")
	}
	if _, err = e.HorseActivityRank(r, id, 1701, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err = e.HorseCommand(r, "match", map[string]int64{"multi": -1}); err == nil {
		t.Fatal("solo bypassed activity fee")
	}
}
