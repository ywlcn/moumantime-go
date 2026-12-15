package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestAllBuildingToolsConditionsProductionAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	if len(cfg.Tables["Tool"]) != 121 {
		t.Fatal("tool config missing")
	}
	for _, row := range cfg.Tables["Tool"] {
		r := &storage.Role{Attributes: map[string]any{}}
		id, b := row.N("tid"), row.N("build")
		if !IsRefusal(e.UnlockBuildTool(r, id)) {
			t.Fatal("locked building", id)
		}
		r.Set(Key(3020, b), 1)
		r.Set(Key(2020, b), row.N("lv"))
		if row.N("tech") > 0 {
			if !IsRefusal(e.UnlockBuildTool(r, id)) {
				t.Fatal("missing tech", id)
			}
			r.Set(Key(1012, row.N("tech")), 1)
		}
		if row.N("pre_tool") > 0 {
			if !IsRefusal(e.UnlockBuildTool(r, id)) {
				t.Fatal("missing previous tool", id)
			}
			r.Set(Key(30020, row.N("pre_tool")), 1)
		}
		r.Set(Key(2020, b), row.N("lv")-1)
		if !IsRefusal(e.UnlockBuildTool(r, id)) {
			t.Fatal("insufficient level", id)
		}
		r.Set(Key(2020, b), row.N("lv"))
		if err := e.UnlockBuildTool(r, id); err != nil {
			t.Fatal(id, err)
		}
		if err := e.UnlockBuildTool(r, id); err != nil {
			t.Fatal("replay", id, err)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var loaded storage.Role
		if err = json.Unmarshal(data, &loaded); err != nil {
			t.Fatal(err)
		}
		if Get(&loaded, Key(30020, id)) != 1 {
			t.Fatal("lost tool")
		}
		// Isolate this tool's production contribution from its tech/predecessor.
		one := &storage.Role{Attributes: map[string]any{}}
		one.Set(Key(3020, b), 1)
		one.Set(Key(2020, b), 1)
		one.Set(Key(4020, b), 100)
		before, err := e.productionProps(one, b)
		if err != nil {
			t.Fatal(err)
		}
		one.Set(Key(30020, id), 1)
		after, err := e.productionProps(one, b)
		if err != nil {
			t.Fatal(err)
		}
		if after[213] <= before[213] {
			t.Fatal("tool production effect missing", id, before, after)
		}
	}
}
