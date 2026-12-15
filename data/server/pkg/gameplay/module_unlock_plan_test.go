package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

// Retains the production scan before module plans for semantic/CPU comparison.
func legacyModuleScan(e *Engine, r *storage.Role) bool {
	changed := false
	for _, m := range e.Config.Tables["Mod"] {
		id := m.N("tid")
		if Get(r, Key(2004, id)) == 0 && e.moduleDayReady(r, id) {
			if ok, err := e.Check(r, m["unlock_con"], 0); err == nil && ok {
				r.Set(Key(2004, id), 1)
				r.Set(Key(4004, id), e.Sec())
				changed = true
			}
		}
	}
	return changed
}

func TestModulePlanMatchesLegacy(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 15, 59, 59, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for _, level := range []int64{0, 1, 20, 47, 100, 1000} {
		for _, days := range []int64{-1, 0, 1, 5, 30, 999} {
			a, b := &storage.Role{Attributes: map[string]any{}}, &storage.Role{Attributes: map[string]any{}}
			for _, r := range []*storage.Role{a, b} {
				r.Set(5001, level)
				r.Set(3061, now.Unix()-days*86400)
				r.Set(Key(1012, 1), 1)
			}
			for pass := 0; pass < 4; pass++ {
				if legacyModuleScan(e, a) != e.reconcileModulePlans(b, cfg.ModuleUnlockPlans()) || !reflect.DeepEqual(a, b) {
					t.Fatalf("level=%d days=%d pass=%d mismatch", level, days, pass)
				}
				// Do not cache calendar or role values between passes.
				now = now.Add(time.Second)
				a.Set(5001, level+int64(pass))
				b.Set(5001, level+int64(pass))
			}
		}
	}
}

func TestModulePlanDuplicateAndFallback(t *testing.T) {
	con := func(k int64, args ...any) any { return []any{k, args} }
	rows := []gameconfig.Row{
		{"tid": int64(1), "open_day": int64(0), "unlock_con": con(11, int64(2))},
		{"tid": int64(1), "open_day": int64(5), "unlock_con": con(9998)},
		{"tid": int64(2), "unlock_con": con(53, int64(1))},
		{"tid": int64(3), "unlock_con": con(9999)},
		{"tid": int64(4), "unlock_con": con(123456)},
		{"tid": int64(114), "open_day": int64(999), "unlock_con": con(31, int64(7))},
		{"tid": int64(5), "unlock_con": []any{int64(18)}},
	}
	cfg := &gameconfig.Catalog{Tables: map[string][]gameconfig.Row{"Mod": rows}, Index: map[string]map[int64]gameconfig.Row{"Mod": {}, "Con": {53: {"ret": "bool"}, 31: {"ret": "bool"}}}}
	for _, r := range rows {
		cfg.Index["Mod"][r.N("tid")] = r
	}
	now := time.Unix(1793000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for _, days := range []int64{0, 5} {
		a, b := &storage.Role{Attributes: map[string]any{}}, &storage.Role{Attributes: map[string]any{}}
		for _, r := range []*storage.Role{a, b} {
			r.Set(3061, now.Unix()-days*86400)
			r.Set(5001, 2)
			r.Set(Key(1012, 7), 1)
		}
		for pass := 0; pass < 4; pass++ {
			if legacyModuleScan(e, a) != e.reconcileModulePlans(b, cfg.ModuleUnlockPlans()) || !reflect.DeepEqual(a, b) {
				t.Fatal("duplicate/fallback mismatch")
			}
		}
		if (Get(b, Key(2004, 1)) > 0) != (days == 5) || Get(b, Key(2004, 114)) != 1 {
			t.Fatal("duplicate last-row day or early policy lost")
		}
	}
}

func BenchmarkModulePlanScan(b *testing.B) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		b.Fatal(err)
	}
	now := time.Unix(1793000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	plans := cfg.ModuleUnlockPlans()
	for _, mode := range []string{"legacy", "plan"} {
		b.Run(mode, func(b *testing.B) {
			r := &storage.Role{Attributes: map[string]any{}}
			r.Set(3061, now.Unix()-86400)
			r.Set(5001, 1)
			for pass := 0; pass < 4; pass++ {
				legacyModuleScan(e, r)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for pass := 0; pass < 4; pass++ {
					if mode == "legacy" {
						legacyModuleScan(e, r)
					} else {
						e.reconcileModulePlans(r, plans)
					}
				}
			}
		})
	}
}

func BenchmarkModulePlanFullSync(b *testing.B) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		b.Fatal(err)
	}
	now := time.Unix(1793000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(3061, now.Unix()-86400)
	r.Set(5001, 1)
	if err := e.Sync(r); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := e.Sync(r); err != nil {
			b.Fatal(err)
		}
	}
}
