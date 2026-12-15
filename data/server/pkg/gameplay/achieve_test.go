package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestAchievementOriginalConfiguration(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, row := range cfg.Tables["Achieve"] {
		r := &storage.Role{Attributes: map[string]any{}}
		r.Set(Key(2004, 106), 1)
		r.Set(1007, row.N("age")-1)
		r.Set(Key(13005, row.N("cost_item")), row.N("cost_count"))
		if _, err := e.ActivateAchievement(r, row.N("tid")); !IsRefusal(err) {
			t.Fatal("age bypass", row.N("tid"), err)
		}
		r.Set(1007, row.N("age"))
		if _, err := e.ActivateAchievement(r, row.N("tid")); err != nil {
			t.Fatal(row.N("tid"), err)
		}
		if Get(r, Key(2035, row.N("tid"))) != 1 {
			t.Fatal("missing activated flag")
		}
		a, err := e.ActivateAchievement(r, row.N("tid"))
		if err != nil || len(a.IDs) != 0 {
			t.Fatal("repeat granted", err)
		}
	}
	// Exact group ranges from the original TbAchieveTask Type index.
	groups := []struct{ start, end, kind int64 }{{1, 40, 39}, {41, 110, 49}, {111, 180, 35}, {181, 246, 42}, {247, 312, 12}, {313, 369, 34}, {370, 439, 48}}
	for _, g := range groups {
		for id := g.start; id <= g.end; id++ {
			row := cfg.Get("AchieveTask", id)
			kind, _ := Args(row["con"])
			if kind != g.kind || row.N("index") != id-g.start+1 {
				t.Fatal("type reconstruction mismatch", id)
			}
			r := &storage.Role{Attributes: map[string]any{}}
			if _, err := e.Value(r, row["con"]); err != nil {
				t.Fatal("unsupported task condition", id, err)
			}
			if err := e.achievementAward(r, NewAward(), row.A("award_item"), row.A("award_count")); err != nil {
				t.Fatal("unsupported reward", id, err)
			}
		}
	}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(1022, cfg.Tables["Giant"][0].N("tid")), 1)
	r.Set(Key(12023, cfg.Tables["Mate"][0].N("tid")), 7)
	r.Set(49099, 12345)
	for kind, want := range map[int64]int64{39: 1, 48: 12345, 49: 7} {
		v, err := e.Value(r, []any{kind, []any{int64(1)}})
		if err != nil || v != want {
			t.Fatal("condition mapping", kind, v, err)
		}
	}
}

func TestAchievementTasksGrantSatisfiedPrefix(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}, State: map[string]int64{}}
	r.Set(Key(2004, 106), 1)
	// Worth covers stages 1-2 (5, 10) and not 3 (25). Mission 250 is one
	// chapter, so only stage 1. Visits are still zero.
	r.Set(14001, 12)
	r.Set(1030, 250)
	a, err := e.AchievementTasks(r, []AchievementTarget{{42, 5}, {12, 4}, {34, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(12035, 42)) != 2 || Get(r, Key(12035, 12)) != 1 || Get(r, Key(12035, 34)) != 0 {
		t.Fatalf("claimed 42=%d 12=%d 34=%d", Get(r, Key(12035, 42)), Get(r, Key(12035, 12)), Get(r, Key(12035, 34)))
	}
	if len(a.IDs) == 0 {
		t.Fatal("no award for the satisfied prefix")
	}
	if _, err = e.AchievementTasks(r, []AchievementTarget{{34, 3}}); !IsRefusal(err) {
		t.Fatal("unearned visit stages granted", err)
	}
	if Get(r, Key(12035, 34)) != 0 {
		t.Fatal("refused claim advanced visits")
	}
	r.Set(1092, 2)
	if _, err = e.AchievementTasks(r, []AchievementTarget{{42, 5}, {34, 3}}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(12035, 42)) != 2 || Get(r, Key(12035, 34)) != 2 {
		t.Fatalf("second claim 42=%d 34=%d", Get(r, Key(12035, 42)), Get(r, Key(12035, 34)))
	}
}

func TestAchievementTeamPowerIncludesCarPercent(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 106), 1)
	r.Set(49099, 436928411)
	r.Set(Key(12035, 48), 31)
	if _, err = e.AchievementTasks(r, []AchievementTarget{{48, 32}}); err == nil {
		t.Fatal("team power below 450 million was claimed")
	}
	r.Set(49099, 436928411)
	r.Set(3098, 40)
	r.Set(4098, 2)
	a, err := e.AchievementTasks(r, []AchievementTarget{{48, 32}})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(12035, 48)) != 32 || len(a.IDs) == 0 {
		t.Fatal("car team power claim", Get(r, Key(12035, 48)), len(a.IDs))
	}
}
