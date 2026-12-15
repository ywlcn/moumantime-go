package progression

import (
	"encoding/json"
	"os"
	"path/filepath"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestActivityDetailsNoopKeepsFullSyncAndRollover(t *testing.T) {
	ctx, reg, s, dir := productionWriteSetup(t)
	now := int64(1792980300)
	ctx.Engine.Now = func() time.Time { return time.Unix(now, 0) }
	initial := func() *storage.Role { return ctx.Initialize(s.Account) }
	_, err := ctx.Store.Transaction(s.Account, initial, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5019), 1); r.Set(1052, 8); return nil })
	if err != nil {
		t.Fatal(err)
	}
	queries := []proto.Request{
		{Module: "activity", Operation: "detail", Data: map[string]any{"activityId": int64(802)}},
		{Module: "activity", Operation: "detailList", Data: []any{map[string]any{"activityId": int64(802)}}},
		{Module: "activity", Operation: "getAllActivityByType", Data: map[string]any{"actType": int64(145)}},
	}
	call := func(q proto.Request) {
		t.Helper()
		out, err := reg.Dispatch(s, q)
		if err != nil || out.Response.Code != nil {
			t.Fatalf("%s %+v %v", q.Operation, out.Response, err)
		}
	}
	for i := 0; i < 3; i++ {
		for _, q := range queries {
			call(q)
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	actorFile := ""
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var r storage.Role
		if json.Unmarshal(b, &r) == nil && r.Account == s.Account {
			actorFile = file
		}
	}
	if actorFile == "" {
		t.Fatal("missing actor file")
	}
	stamp := time.Unix(1234567890, 0)
	if err = os.Chtimes(actorFile, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(actorFile)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		for _, q := range queries {
			call(q)
		}
	}
	info, err := os.Stat(actorFile)
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("unchanged detail wrote role %v %v", info, err)
	}
	after, _ := os.ReadFile(actorFile)
	if string(before) != string(after) {
		t.Fatal("no-op changed payload")
	}
	var old storage.Role
	if err = json.Unmarshal(before, &old); err != nil {
		t.Fatal(err)
	}
	var previous gameplay.ActivityProgress
	if err = json.Unmarshal(old.Data["activity:802"], &previous); err != nil {
		t.Fatal(err)
	}
	// A refusal after the pre-handler Sync must roll back even across a week.
	now += 7 * 86400
	bad := proto.Request{Module: "activity", Operation: "detail", Data: map[string]any{"activityId": int64(-1)}}
	out, err := reg.Dispatch(s, bad)
	if err != nil || out.Response.Code == nil {
		t.Fatalf("invalid detail %+v %v", out.Response, err)
	}
	info, err = os.Stat(actorFile)
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatal("refusal persisted Sync")
	}
	call(queries[0])
	after, err = os.ReadFile(actorFile)
	if err != nil {
		t.Fatal(err)
	}
	var current storage.Role
	if err = json.Unmarshal(after, &current); err != nil {
		t.Fatal(err)
	}
	var next gameplay.ActivityProgress
	if err = json.Unmarshal(current.Data["activity:802"], &next); err != nil {
		t.Fatal(err)
	}
	if next.Period == previous.Period || !next.Joined || next.Union != 8 {
		t.Fatalf("rollover/participation skipped: old=%+v next=%+v", previous, next)
	}
	info, _ = os.Stat(actorFile)
	if info.ModTime().Equal(stamp) {
		t.Fatal("real period change not committed")
	}
}
