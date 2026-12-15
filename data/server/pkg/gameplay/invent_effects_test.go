package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestInventOriginalConfiguredEffectsReachCombatAndPower(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 10000000001, Account: "invent-effects-fixture", Attributes: map[string]any{}}
	if err = e.InventPrepare(r); err != nil {
		t.Fatal("unlocked-invent regression", err)
	}
	if err = e.InventTeam(r, &battle.Team{}); err != nil {
		t.Fatal("unused-invent combat regression", err)
	}
	r.Set(Key(2004, 6400), true)
	r.Set(Key(8333, 1), true)
	r.Set(Key(7333, 101), int64(123))
	for _, effectID := range []int64{11, 21, 31, 41, 51, 61} {
		effect := cfg.Get("InventEffect", effectID)
		if err = writePrivate(r, InventRecordsKey, map[int64]InventPublic{123: {ID: 123, Tid: 1, State: 2, TypeTid: 1, SlotTid: 1, EffectID: effectID, PropList: []InventProp{}}}); err != nil {
			t.Fatal(err)
		}
		team := &battle.Team{}
		if err = e.InventTeam(r, team); err != nil {
			t.Fatal(effectID, err)
		}
		if effect.N("effect") == 6008 && team.Bonuses[effect.N("effect_param")] != effect.N("effect_value") {
			t.Fatal("actual configured increase not passed to combat", effectID, team.Bonuses)
		}
		if effect.N("effect") == 6010 && team.EnemyBonuses[116] != 10 {
			t.Fatal("actual configured enemy healing suppression missing", team.EnemyBonuses)
		}
		power, er := e.InventPower(r)
		if er != nil || power != effect.N("power") {
			t.Fatal("actual configured exhibition power missing", power, er)
		}
	}
}
