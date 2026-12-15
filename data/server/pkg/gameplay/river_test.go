package gameplay

import (
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestRiverAllLevelsAndPermanentCombatEffects(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "river", Attributes: map[string]any{}}
	shared := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 116), 1)
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(2022, 102001), 100)
	base, err := e.combatGiant(r, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	g := &UnionData{ID: 1, Level: 1, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: r.Account, Job: 1}}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{1: g}}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	roles := map[string]*storage.Role{r.Account: r}
	for _, row := range cfg.Tables["RiverAttr"] {
		lv, count := row.N("tid"), row.N("count")
		r.Set(3165, lv-1)
		r.Set(6165, count-1)
		if _, err := e.UnionCommand(shared, roles, r, "river:upgrade", nil); err == nil || Get(r, 3165) != lv-1 {
			t.Fatalf("level %d threshold bypass", lv)
		}
		r.Set(6165, count)
		if _, err := e.UnionCommand(shared, roles, r, "river:upgrade", nil); err != nil {
			t.Fatalf("level %d: %v", lv, err)
		}
		if Get(r, 3165) != lv || Get(r, 6165) != count {
			t.Fatalf("level %d consumed cumulative count", lv)
		}
		for index := 0; index < 2; index++ {
			_, rate, err := e.giantDevelopmentBonus(r, 102001, index)
			if err != nil || rate != gameconfig.Number(row.A("build_attrs")[index]) {
				t.Fatalf("level %d bonus %d: %d %v", lv, index, rate, err)
			}
		}
	}
	if _, err := e.UnionCommand(shared, roles, r, "river:upgrade", nil); err == nil {
		t.Fatal("max level accepted")
	}
	r.Set(3165, 100) // Exactly +100% attack and HP in the pinned configuration.
	boost, err := e.combatGiant(r, 102001, 1)
	if err != nil || math.Abs(float64(boost.Attack-2*base.Attack)) > 1 || math.Abs(float64(boost.HP-2*base.HP)) > 1 {
		t.Fatalf("combat bonus absent: %v %v %v", base, boost, err)
	}
	if _, err := e.UnionCommand(shared, roles, r, "leave", nil); err != nil {
		t.Fatal(err)
	}
	after, err := e.combatGiant(r, 102001, 1)
	if err != nil || after.Attack != boost.Attack || after.HP != boost.HP {
		t.Fatal("leaving removed permanent bonus", err)
	}
	if _, err := e.UnionCommand(shared, roles, r, "river:upgrade", nil); err == nil {
		t.Fatal("nonmember upgraded")
	}
}
