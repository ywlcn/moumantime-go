package battle

import (
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestSpecialEffectPolicies(t *testing.T) {
	f := fixtureFight(t)
	f.addBuff(0, 0, 201, 1, 0)
	f.specialEffect(0, 0, gameconfig.Row{"tid": int64(1), "type": int64(10), "value": []any{int64(0), int64(0), int64(1)}}, 1, 0, 0)
	if f.attr(0, 103) != 0 {
		t.Fatal("dispel retained modifier")
	}
	f.f[1].shield = 500
	f.specialEffect(0, 1, gameconfig.Row{"tid": int64(1), "type": int64(35), "value": []any{int64(1000), int64(0)}}, 1, 0, 0)
	if f.f[1].shield != 500 || f.f[1].hp != 900 {
		t.Fatal("piercing damage did not preserve shield")
	}
	f.specialEffect(0, 1, gameconfig.Row{"tid": int64(1), "type": int64(47)}, 1, 0, 0)
	if f.f[1].shield != 0 {
		t.Fatal("shield removal failed")
	}
	f.specialEffect(0, 1, gameconfig.Row{"tid": int64(1), "type": int64(57), "value": []any{int64(201), int64(100000)}}, 1, 0, 0)
	if len(f.f[1].buffs) != 8 {
		t.Fatal("stack count not bounded")
	}
}

func TestEveryConfiguredEffectHasExecutionPolicy(t *testing.T) {
	f := fixtureFight(t)
	supported := map[int64]bool{}
	for _, kind := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 49, 50, 51, 53, 55, 56, 57, 58, 59} {
		supported[kind] = true
	}
	for _, row := range f.cfg.Tables["FightEffect"] {
		if !supported[row.N("type")] {
			t.Fatalf("effect %d has unhandled type %d", row.N("tid"), row.N("type"))
		}
		f.f[0].hp = 1000
		f.f[1].hp = 1000
		f.f[0].buffs = nil
		f.f[1].buffs = nil
		f.f[0].mods = nil
		f.f[1].mods = nil
		f.budget = 20000
		f.report.Items = nil
		f.effect(0, row.N("tid"), 3, 0, 0)
		if f.f[0].hp < 0 || f.f[1].hp < 0 || f.f[0].hp > 1000 || f.f[1].hp > 1000 {
			t.Fatalf("invalid health for effect %d", row.N("tid"))
		}
	}
}
