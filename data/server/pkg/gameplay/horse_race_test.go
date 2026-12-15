package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestHorseDurableThreeRoundSettlement(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	r.Set(Key(2004, 8006), 1)
	r.Set(Key(13005, 168001), 1000)
	m, err := e.HorseNew(r, 1)
	if err != nil {
		t.Fatal(err)
	}
	id := m.ID
	if Get(r, Key(13005, 168001)) != 900 {
		t.Fatal("entry cost not charged")
	}
	again, err := e.HorseNew(r, 1)
	if err != nil || again.ID != id || Get(r, Key(13005, 168001)) != 900 {
		t.Fatal("duplicate match charged", err)
	}
	command := func(op string, round int64, args map[string]int64, ok bool) any {
		t.Helper()
		if args == nil {
			args = map[string]int64{}
		}
		args["matchId"] = id
		args["roundIndex"] = round
		// Match the production transaction: refusals must discard the working role.
		raw, _ := json.Marshal(r)
		var working storage.Role
		_ = json.Unmarshal(raw, &working)
		data, _, err := e.HorseCommand(&working, op, args)
		if (err == nil) != ok {
			t.Fatalf("%s err=%v", op, err)
		}
		if err == nil {
			r = &working
		}
		return data
	}
	command("getReward", 0, nil, false)
	for round := int64(0); round < 3; round++ {
		command("selectHorse", round, map[string]int64{"horseTypeTid": round + 1}, true)
		command("aiSelectHorse", round, nil, true)
		command("startRound", round, nil, true)
		command("endRaceGame", round, nil, false)
		command("releaseSkill", round, map[string]int64{"slotStartIndex": 0, "slotEndIndex": 1, "time": 9000000000000}, false)
		now = now.Add(10 * time.Second)
		_, snapshot, err := e.HorseCommand(r, "AiReleaseSkill", map[string]int64{"matchId": id, "roundIndex": round})
		if err != nil || len(snapshot) < 2 || snapshot[len(snapshot)-1].Code != 5174001 {
			t.Fatal("missing race snapshot", err)
		}
		for _, p := range snapshot {
			if p.Code == 5174002 {
				t.Fatal("bot overwrote human skill slots")
			}
		}
		botMatch, err := readPrivate[HorseMatch](r, "horse:match")
		if err != nil || len(botMatch.Horses[1].Releases) == 0 {
			t.Fatal("bot did not cast", err)
		}
		_, replay, err := e.HorseCommand(r, "AiReleaseSkill", map[string]int64{"matchId": id, "roundIndex": round})
		if err != nil || len(replay) != 1 {
			t.Fatal("same-time polling cast twice", err)
		}
		for _, raw := range snapshot[len(snapshot)-1].Data.([]any) {
			v := raw.(map[string]any)
			if _, ok := v["frame"]; !ok {
				t.Fatal("client snapshot frame missing")
			}
			if _, ok := v["activeSkills"]; !ok {
				t.Fatal("client snapshot activeSkills missing")
			}
		}
		command("releaseSkill", round, map[string]int64{"slotStartIndex": 0, "slotEndIndex": 1}, true)
		command("releaseSkill", round, map[string]int64{"slotStartIndex": 0, "slotEndIndex": 1}, false)
		// Restart serialization between the skill and settlement.
		raw, _ := json.Marshal(r)
		var restored storage.Role
		if err = json.Unmarshal(raw, &restored); err != nil {
			t.Fatal(err)
		}
		r = &restored
		now = now.Add(60 * time.Second)
		command("endRaceGame", round, nil, true)
		ranks := command("getRanking", round, nil, true).(map[string]any)["result"].(map[int64][]HorseRank)
		if len(ranks[round]) != 4 {
			t.Fatal("missing authoritative rank")
		}
	}
	command("getReward", 2, nil, true)
	balance, exp := Get(r, Key(13005, 168001)), Get(r, 5302)
	if balance <= 900 || exp <= 0 || Get(r, 14302) != 1 {
		t.Fatal("missing settlement", balance, exp)
	}
	command("getReward", 2, nil, false)
	if Get(r, Key(13005, 168001)) != balance {
		t.Fatal("duplicate payout")
	}
	if _, err = e.HorseLevelReward(r, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = e.HorseLevelReward(r, 1); err == nil {
		t.Fatal("duplicate level reward")
	}
	now = now.Add(24 * time.Hour)
	e.HorseDaily(r)
	if Get(r, 8302) != 0 || Get(r, 14302) != 1 {
		t.Fatal("daily reset lost total")
	}
}
