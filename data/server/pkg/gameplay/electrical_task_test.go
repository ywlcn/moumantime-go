package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestElectricalAllTasksStageBarriersAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if err = e.FinishElectricalTask(r); !IsRefusal(err) {
		t.Fatal("locked tasks accepted")
	}
	r.Set(Key(2004, 5059), 1)
	for _, row := range cfg.Tables["ElectricalTask"] {
		id, step := row.N("tid"), row.N("step")
		if _, err = e.ClaimElectricalTask(r, step); !IsRefusal(err) {
			t.Fatal("early stage reward", id, err)
		}
		before, _ := json.Marshal(r)
		if err = e.FinishElectricalTask(r); !IsRefusal(err) {
			t.Fatal("missing donation accepted", id, err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("failed donation changed state")
		}
		r.Set(Key(13005, row.N("cost_item")), row.N("cost_count"))
		if err = e.FinishElectricalTask(r); err != nil {
			t.Fatal(id, err)
		}
		if Get(r, 11007) != id || Get(r, Key(13005, row.N("cost_item"))) != 0 {
			t.Fatal("wrong donation", id)
		}
		next := cfg.Get("ElectricalTask", id+1)
		if next == nil || next.N("step") != step {
			if err = e.FinishElectricalTask(r); !IsRefusal(err) {
				t.Fatal("unclaimed stage bypassed", id)
			}
			a, err := e.ClaimElectricalTask(r, step)
			if err != nil || len(a.IDs) != 1 {
				t.Fatal("stage reward", err)
			}
			a, err = e.ClaimElectricalTask(r, step)
			if err != nil || len(a.IDs) != 0 {
				t.Fatal("duplicate reward", err)
			}
			data, _ := json.Marshal(r)
			var restored storage.Role
			if err = json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			r = &restored
		}
	}
	if Get(r, 11007) != 36 {
		t.Fatal("not all original tasks exercised")
	}
}
