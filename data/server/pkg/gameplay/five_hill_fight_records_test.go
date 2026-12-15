package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFiveHillFightRecordsScopeAndIntegrity(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	actor := &storage.Role{ID: 11, Account: "one", Attributes: map[string]any{}}
	actor.Set(1061, 1)
	actor.Set(Key(2004, 5037), 1)
	world := &storage.Role{ID: 9000000000863, Account: "world"}
	social := FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]FiveHillSocialMember{11: {Account: "one", Team: 1}, 12: {Account: "two", Team: 2}}, Teams: map[int64][]int64{1: {11}, 2: {12}}}
	if err := writePrivate(world, FiveHillSocialKey, social); err != nil {
		t.Fatal(err)
	}
	archive := FiveHillFightArchive{Begin: 800, Records: map[int64][]FiveHillFightRecord{11: {{AttackPlayerID: 11, DefendPlayerID: 12, TimeSec: 900, DeltaScore: 5, WinFlag: true, ReportID: "test-one"}, {AttackPlayerID: 12, DefendPlayerID: 11, TimeSec: 950, DeltaScore: -2, WinFlag: false}}, 12: {{AttackPlayerID: 12, DefendPlayerID: 13, TimeSec: 920}}}}
	if _, err := e.FiveHillFightRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("missing archive accepted", err)
	}
	if err := writePrivate(world, FiveHillFightArchiveKey, archive); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal([]*storage.Role{actor, world})
	data, err := e.FiveHillFightRecords(world, actor, 863)
	if err != nil {
		t.Fatal(err)
	}
	rows := data.(map[string]any)["fightLogList"].([]FiveHillFightRecord)
	if len(rows) != 2 || rows[0].ReportID != "test-one" || rows[1].DeltaScore != -2 {
		t.Fatal(data)
	}
	after, _ := json.Marshal([]*storage.Role{actor, world})
	if string(before) != string(after) {
		t.Fatal("read mutated state")
	}
	for name, change := range map[string]func(*FiveHillFightArchive){
		"wrong period":         func(a *FiveHillFightArchive) { a.Begin-- },
		"missing reader":       func(a *FiveHillFightArchive) { delete(a.Records, 11) },
		"foreign participants": func(a *FiveHillFightArchive) { a.Records[11][0].AttackPlayerID = 13 },
		"future record":        func(a *FiveHillFightArchive) { a.Records[11][1].TimeSec = 1001 },
		"old record":           func(a *FiveHillFightArchive) { a.Records[11][0].TimeSec = 799 },
		"descending records":   func(a *FiveHillFightArchive) { a.Records[11][0].TimeSec = 960 },
		"unsafe score":         func(a *FiveHillFightArchive) { a.Records[11][0].DeltaScore = 9007199254740992 },
		"duplicate replay":     func(a *FiveHillFightArchive) { a.Records[11][1].ReportID = "test-one" },
		"self fight":           func(a *FiveHillFightArchive) { a.Records[11][0].DefendPlayerID = 11 },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(archive)
			var a FiveHillFightArchive
			_ = json.Unmarshal(raw, &a)
			change(&a)
			_ = writePrivate(world, FiveHillFightArchiveKey, a)
			if _, err := e.FiveHillFightRecords(world, actor, 863); !IsRefusal(err) {
				t.Fatal("invalid accepted", err)
			}
		})
	}
	archive.Records[11] = nil
	_ = writePrivate(world, FiveHillFightArchiveKey, archive)
	data, err = e.FiveHillFightRecords(world, actor, 863)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(data)
	if string(raw) != "{\"fightLogList\":[]}" {
		t.Fatal(string(raw))
	}
	actor.Account = "impostor"
	if _, err = e.FiveHillFightRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("account mismatch accepted")
	}
	actor.Account = "one"
	e.Now = func() time.Time { return time.Unix(1300, 0) }
	if _, err = e.FiveHillFightRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("expired accepted")
	}
}
