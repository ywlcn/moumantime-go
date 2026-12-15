package gameplay

import (
	"reflect"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestCompanionEffectsAndLoveBoundary(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 403), 1)
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(2022, 102001), 100)
	base, err := e.combatGiant(r, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Four valid installed properties are resolved with their configured target groups.
	r.Set(Key(4093, 5), 10)
	r.Set(Key(3093, 5), 1)
	var attackProp gameconfig.Row
	for _, p := range cfg.Tables["AssistPropLib"] {
		if cfg.Get("AssistSlot", p.N("slot")).N("type") == 0 && cfg.Get("AssistEffect", p.N("effect")).N("effect") == 1002 {
			attackProp = p
			break
		}
	}
	if attackProp == nil {
		t.Fatal("no configured attack advisor")
	}
	slot := attackProp.N("slot")
	r.Set(Key(4093, slot), 10)
	r.Set(Key(3093, slot), 1)
	r.Set(Key(25093, attackProp.N("tid")), 1)
	r.Set(Key(7093, attackProp.N("tid")), 1000)
	group, key := e.assistGroup(attackProp)
	index := int64(-1)
	for i, v := range group.A(key) {
		if gameconfig.Number(v) == 102001 {
			index = int64(i)
			break
		}
	}
	if index < 0 {
		t.Fatal("fixture giant not in pool")
	}
	r.Set(Key(6093, attackProp.N("tid")), index)
	boost, err := e.combatGiant(r, 102001, 1)
	if err != nil || boost.Attack <= base.Attack {
		t.Fatalf("advisor has no battle effect: %v %v %v", base, boost, err)
	}
	r.Set(Key(6093, attackProp.N("tid")), int64(len(group.A(key))))
	if _, err := e.combatGiant(r, 102001, 1); err == nil {
		t.Fatal("invalid target accepted")
	}
	r.Set(Key(6093, attackProp.N("tid")), index)
	if err := e.unlockMate(r, 103000); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(2023, 103000), 100)
	if err := e.MateDerived(r); err != nil {
		t.Fatal(err)
	}
	team := battle.Team{Attack: 100, HP: 1000}
	if err := e.companionTeam(r, &team); err != nil {
		t.Fatal(err)
	}
	if team.Attack <= 100 || team.HP <= 1000 {
		t.Fatal("charm team bonuses missing", team)
	}
	power, err := e.companionPower(r)
	if err != nil || power < cfg.Get("Mate", 103000).N("add_power") {
		t.Fatal("mate power missing", power, err)
	}
	if err := e.unlockMate(r, 103004); err != nil {
		t.Fatal(err)
	}
	for _, row := range cfg.Tables["MateLoveLv"] {
		if row.N("mate") != 103004 || row.N("lv") != 0 {
			continue
		}
		for _, c := range row.A("upgrade_con") {
			_, args := Args(c)
			r.Set(Key(4023, gameconfig.Number(args[1])), 1)
		}
	}
	if _, err := e.Mate(r, "upgradeLove", 103004, 0, 0); err != nil {
		t.Fatal("current-level conditions rejected", err)
	}
	if Get(r, Key(7023, 103004)) != 1 || Get(r, Key(5023, 103004)) != 6 || Get(r, Key(2004, 405)) != 1 {
		t.Fatal("love did not promote to myth", Get(r, Key(7023, 103004)), Get(r, Key(5023, 103004)), Get(r, Key(2004, 405)))
	}
	if _, err := e.Mate(r, "upgradeLove", 103004, 0, 0); err == nil {
		t.Fatal("next level accepted without upgraded skins")
	}
	if _, err := e.Mate(r, "loveGiant", 103004, 102001, 0); err != nil {
		t.Fatal(err)
	}
	first := battle.Team{Giants: []battle.Giant{{Tid: 102001}}, HP: 1000, Attack: 100}
	second := first
	if err := e.companionTeam(r, &first); err != nil {
		t.Fatal(err)
	}
	if err := e.companionTeam(r, &second); err != nil {
		t.Fatal(err)
	}
	if len(first.Skills) != 1 || !reflect.DeepEqual(first, second) {
		t.Fatal("love combat skill missing or rebuild drift")
	}
}
