package gameplay

import (
	"encoding/json"
	"testing"
	"time"

	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func TestActivityDetailMemoFollowsRoleProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time {
		return time.Date(2031, 3, 4, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	}}
	var id, attr, condition int64
	var unlock int64
	var kind int64
	for _, d := range genericActivityDefinitions() {
		if !memoizableActivity(d.ID) || d.ID == 858 {
			continue
		}
		for _, c := range d.Conditions {
			if c.Attribute > 1000 && !c.Client && c.Type != 1 && c.Type != 389 && c.SourceID == 0 {
				id, attr, condition, unlock, kind = d.ID, c.Attribute, c.ID, d.Unlock, d.Type
				break
			}
		}
		if id != 0 {
			break
		}
	}
	if id == 0 {
		t.Fatal("no attribute-backed activity condition")
	}
	role := &storage.Role{Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	role.Set(1325, 987654)
	role.Set(13323, 987654)
	role.Set(Key(2004, unlock), 1)
	if kind == 105 {
		role.Set(Key(2004, 1003), 1)
	}
	role.Set(attr, 1)
	if _, err = e.ActivityDetail(role, id); err != nil {
		t.Fatal(err)
	}
	role.Set(attr, 4242)
	second, err := e.ActivityDetail(role, id)
	if err != nil {
		t.Fatal(err)
	}
	list := second.(map[string]any)["conditionDataList"].([]any)
	found := false
	for _, raw := range list {
		row := raw.(map[string]any)
		var cid int64
		switch v := row["conditionId"].(type) {
		case int64:
			cid = v
		case int:
			cid = int64(v)
		}
		if cid != condition {
			continue
		}
		found = true
		if row["value"] != "4242" {
			t.Fatalf("activity %d condition %d stayed at %v", id, condition, row["value"])
		}
	}
	if !found {
		t.Fatalf("activity %d condition %d missing", id, condition)
	}
}
