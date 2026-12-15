package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestFacilityAllChainsConditionsAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	if len(cfg.Tables["Facility"]) != 108 {
		t.Fatal("facility config missing")
	}
	if e.UnlockFacility(r, -1) == nil {
		t.Fatal("invalid facility accepted")
	}
	for _, f := range cfg.Tables["Facility"] {
		id, b := f.N("tid"), f.N("build")
		need := f.N("need_factory_lv") * e.Factory(b).N("work_count")
		r.Set(Key(3020, b), 0)
		if e.UnlockFacility(r, id) == nil {
			t.Fatal("locked building accepted", id)
		}
		r.Set(Key(3020, b), 1)
		r.Set(Key(4020, b), need)
		if pre := f.N("pre_facility"); pre > 0 {
			r.Set(Key(29020, pre), 0)
			if e.UnlockFacility(r, id) == nil {
				t.Fatal("skipped predecessor", id)
			}
			r.Set(Key(29020, pre), 1)
		}
		r.Set(Key(4020, b), need-1)
		if e.UnlockFacility(r, id) == nil {
			t.Fatal("insufficient workers", id)
		}
		r.Set(Key(4020, b), need)
		if err = e.UnlockFacility(r, id); err != nil {
			t.Fatal(id, err)
		}
		if e.UnlockFacility(r, id) == nil {
			t.Fatal("duplicate accepted", id)
		}
	}
	data, _ := json.Marshal(r)
	var loaded storage.Role
	if err = json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	for _, f := range cfg.Tables["Facility"] {
		if Get(&loaded, Key(29020, f.N("tid"))) != 1 {
			t.Fatal("lost facility")
		}
	}
	// Every facility skill must affect only its configured soldier type and property.
	for _, f := range cfg.Tables["Facility"] {
		one := &storage.Role{Attributes: map[string]any{}}
		one.Set(Key(29020, f.N("tid")), 1)
		s := cfg.Get("Skill", gameconfig.Number(f.A("unlock_skills")[0]))
		ef := cfg.Get("Effect", s.N("effect"))
		v, er := e.SkillValue(s.N("tid"), 1)
		if er != nil {
			t.Fatal(er)
		}
		for _, g := range cfg.Tables["Giant"] {
			for index := 0; index < 2; index++ {
				flat, rate, er := e.giantDevelopmentBonus(one, g.N("tid"), index)
				if er != nil {
					t.Fatal(er)
				}
				var wantFlat, wantRate int64
				if g.N("soldier_type") == s.N("effect_arg") {
					if ef.N("prop") == int64(112+index) {
						wantFlat = v
					}
					if ef.N("prop") == int64(104+index) {
						wantRate = v
					}
				}
				if flat != wantFlat || rate != wantRate {
					t.Fatalf("facility %d giant %d: %d/%d want %d/%d", f.N("tid"), g.N("tid"), flat, rate, wantFlat, wantRate)
				}
			}
		}
	}
}
