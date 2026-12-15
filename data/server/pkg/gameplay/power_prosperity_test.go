package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
)

func TestProsperityOriginalCoreSources(t *testing.T) {
	e := buildRemainingEngine(t)
	r := &storage.Role{Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	r.Set(5001, 1751)
	p, err := e.Prosperity(r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Parts["leader"] != 94000000000 || p.Percent != 2340 || p.Total != 313960000000 {
		t.Fatalf("native leader sources %+v", p)
	}
	// None of these combat/production projections are direct 2123 inputs.
	for _, id := range []int64{62099, 61099, 60099, 57099, 56099, 49099} {
		r.Set(id, 999999999)
	}
	q, err := e.Prosperity(r)
	if err != nil || q.Total != p.Total {
		t.Fatalf("derived combat leaked: %+v %v", q, err)
	}
	r.Set(Key(8005, 110016), 3)
	q, err = e.Prosperity(r)
	if err != nil || q.Parts["items"] != 300 || q.Total != 313960001002 {
		t.Fatalf("item usage source %+v %v", q, err)
	}
	r.Set(Key(1021, 1), 10)
	r.Set(Key(2021, 1), 101)
	q, err = e.Prosperity(r)
	if err != nil || q.Parts["soldiers"] != 10*e.Config.Get("Soldier", 101).N("power") {
		t.Fatalf("configured soldier source %+v %v", q, err)
	}
}

func TestProsperityHistoryAndPersistence(t *testing.T) {
	e := buildRemainingEngine(t)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func() *storage.Role {
		return &storage.Role{Account: "prosperity", Attributes: map[string]any{"5001": 1751}}
	}
	r, err := s.Transaction("prosperity", init, func(r *storage.Role) error { return e.PowerDerived(r) })
	if err != nil {
		t.Fatal(err)
	}
	want := Get(r, 62099)
	if want != 313960000000 || Get(r, 24001) != want {
		t.Fatalf("total/history %d/%d", want, Get(r, 24001))
	}
	r, err = s.Transaction("prosperity", init, func(r *storage.Role) error { r.Set(5001, 1); return e.PowerDerived(r) })
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 62099) >= want || Get(r, 24001) != want {
		t.Fatal("history must remain monotonic")
	}
	r, err = s.LoadOrCreate("prosperity", nil)
	if err != nil || Get(r, 24001) != want {
		t.Fatal("committed history lost", err)
	}
}

func TestProsperityGodhoodNativeSourcesAndGate(t *testing.T) {
	e := buildRemainingEngine(t)
	// Minimal anonymized fragment from the UI regression role: no account,
	// session, rewards, guild or unrelated saved module data.
	r := &storage.Role{Attributes: map[string]any{"5001": 1751}}
	r.Set(Key(1022, 102102), 1)
	r.Set(Key(46022, 102102), 30)
	r.Set(Key(47022, 102102), 1)
	r.Set(Key(50022, 102102), 1)
	before, err := e.Prosperity(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(Key(2004, 6420), 1)
	after, err := e.Prosperity(r)
	if err != nil {
		t.Fatal(err)
	}
	if after.Parts["giants"]-before.Parts["giants"] != 500000 || after.Total-before.Total != 1670000 {
		t.Fatalf("native godhood lv/stage/engraving mismatch: before=%+v after=%+v", before, after)
	}
	r.Set(Key(1022, 102102), 0)
	locked, err := e.Prosperity(r)
	if err != nil || locked.Parts["giants"] != 0 {
		t.Fatal("locked giant received prosperity", locked, err)
	}
}

// Optional developer snapshot remains outside source control and is never written.
func TestProsperityReadOnlySnapshot(t *testing.T) {
	path := os.Getenv("PROSPERITY_SNAPSHOT")
	if path == "" {
		t.Skip("no read-only snapshot")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r storage.Role
	if err = json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	e := buildRemainingEngine(t)
	p, err := e.Prosperity(&r)
	if err != nil {
		t.Fatal(err)
	}
	b, err = json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(b))
	if report := os.Getenv("PROSPERITY_REPORT"); report != "" {
		if err = os.WriteFile(report, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	sg, _ := e.schoolGiantPower(&r)
	t.Logf("schoolGiant=%d", sg)
}
