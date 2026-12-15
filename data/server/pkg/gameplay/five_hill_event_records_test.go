package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFiveHillEventRecordsScopeAndIntegrity(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	actor := &storage.Role{ID: 11, Account: "one", Attributes: map[string]any{}}
	actor.Set(1061, 1)
	actor.Set(Key(2004, 5037), 1)
	world := &storage.Role{ID: 9000000000863, Account: "world"}
	social := FiveHillSocial{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, Members: map[int64]FiveHillSocialMember{11: {Account: "one", Team: 1}}, Teams: map[int64][]int64{1: {11}}}
	if err := writePrivate(world, FiveHillSocialKey, social); err != nil {
		t.Fatal(err)
	}
	archive := FiveHillEventArchive{Begin: 800, Records: map[int64][]FiveHillArchivedEvent{11: {{TimeSec: 900, Record: FiveHillEventRecord{EventCfgID: 1, Points: 3, Score: 5, AwardData: &Award{IDs: []int64{1}, Counts: []int64{2}}}}, {TimeSec: 950, Record: FiveHillEventRecord{EventCfgID: 2, Points: 2, Score: -1, FogTime: 10}}}, 12: {{TimeSec: 920, Record: FiveHillEventRecord{EventCfgID: 99}}}}}
	if _, err := e.FiveHillEventRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("missing archive accepted", err)
	}
	raw, _ := json.Marshal(archive)
	if err := writePrivate(world, FiveHillEventArchiveKey, archive); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal([]*storage.Role{actor, world})
	data, err := e.FiveHillEventRecords(world, actor, 863)
	if err != nil {
		t.Fatal(err)
	}
	rows := data.(map[string]any)["fiveHillLogList"].([]FiveHillEventRecord)
	if len(rows) != 2 || rows[0].AwardData.Counts[0] != 2 || rows[1].Score != -1 {
		t.Fatal(data)
	}
	after, _ := json.Marshal([]*storage.Role{actor, world})
	if string(before) != string(after) {
		t.Fatal("query mutated state")
	}
	for name, change := range map[string]func(*FiveHillEventArchive){
		"period":         func(a *FiveHillEventArchive) { a.Begin-- },
		"reader":         func(a *FiveHillEventArchive) { delete(a.Records, 11) },
		"future":         func(a *FiveHillEventArchive) { a.Records[11][1].TimeSec = 1001 },
		"old":            func(a *FiveHillEventArchive) { a.Records[11][0].TimeSec = 799 },
		"order":          func(a *FiveHillEventArchive) { a.Records[11][0].TimeSec = 960 },
		"config":         func(a *FiveHillEventArchive) { a.Records[11][0].Record.EventCfgID = 0 },
		"unsafe":         func(a *FiveHillEventArchive) { a.Records[11][0].Record.Score = 9007199254740992 },
		"award lengths":  func(a *FiveHillEventArchive) { a.Records[11][0].Record.AwardData.Counts = nil },
		"negative award": func(a *FiveHillEventArchive) { a.Records[11][0].Record.AwardData.Counts[0] = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			var a FiveHillEventArchive
			_ = json.Unmarshal(raw, &a)
			change(&a)
			_ = writePrivate(world, FiveHillEventArchiveKey, a)
			if _, err := e.FiveHillEventRecords(world, actor, 863); !IsRefusal(err) {
				t.Fatal("invalid accepted", err)
			}
		})
	}
	archive.Records[11] = nil
	_ = writePrivate(world, FiveHillEventArchiveKey, archive)
	data, err = e.FiveHillEventRecords(world, actor, 863)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(data)
	if string(encoded) != "{\"fiveHillLogList\":[]}" {
		t.Fatal(string(encoded))
	}
	actor.Account = "impostor"
	if _, err = e.FiveHillEventRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("account mismatch")
	}
	actor.Account = "one"
	e.Now = func() time.Time { return time.Unix(1300, 0) }
	if _, err = e.FiveHillEventRecords(world, actor, 863); !IsRefusal(err) {
		t.Fatal("expired")
	}
}
