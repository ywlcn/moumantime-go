package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestNormalPloyGuideRequiresStoredMaximum(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	con := []any{int64(1073), []any{int64(5)}}
	check := func(want int64) {
		t.Helper()
		got, er := e.Value(r, con)
		if er != nil || got != want {
			t.Fatalf("guide value=%d want=%d err=%v", got, want, er)
		}
	}
	var normal, best int64
	for _, p := range cfg.Tables["Ploy"] {
		id := p.N("tid")
		if cfg.Get("Item", id).N("quality") > 5 {
			best = id
		} else {
			normal = id
		}
	}
	if normal == 0 || best == 0 {
		t.Fatal("fixture missing both strategy quality groups")
	}
	check(0)
	r.Set(Key(16122, best), 99)
	check(0)
	r.Set(Key(16122, normal), 4)
	check(0)
	r.Set(Key(16122, normal), 5)
	check(1)
	r.Set(Key(16122, normal), 0)
	r.Set(Key(16122, 999999), 99)
	check(0)
}
