package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestPloyNormalProgressionDrawGuaranteeLimitsAndDeduce(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	e.PloyDaily(r)
	if Get(r, 15122) != 1 {
		t.Fatal("client resonance bootstrap missing")
	}
	r.Set(4122, 99)
	r.Set(Key(13005, 110134), 1)
	draw, err := e.PloyDraw(r, 1, false)
	if err != nil || len(draw.DrawRet) != 1 || e.Config.Get("Item", draw.DrawRet[0]).N("quality") < 5 || Get(r, 4122) != 100 || Get(r, Key(13005, 110134)) != 0 {
		t.Fatal(draw, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := e.PloyDraw(r, 1, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.PloyDraw(r, 1, true); err == nil {
		t.Fatal("free draw limit bypassed")
	}
	id := int64(123000)
	p, _ := ployRead(r)
	p[id] = map[int64]int64{6: 2, 3: 1, 1: 4}
	r.Set(Key(16122, id), 6)
	if err := writePrivate(r, PloyKey, p); err != nil {
		t.Fatal(err)
	}
	migrated, err := e.PloyMigrateDeduce(r)
	if err != nil || len(migrated.Counts) != 1 || migrated.Counts[0] != 36 {
		t.Fatal(migrated, err)
	}
	p, _ = ployRead(r)
	if p[id][6] != 1 || p[id][1] != 40 {
		t.Fatal("migrate units", p[id])
	}
	again, err := e.PloyMigrateDeduce(r)
	if err != nil || len(again.IDs) != 0 {
		t.Fatal("duplicate migration", again, err)
	}
	next := e.ployDeduceRow(e.Config.Get("Item", id).N("quality"), 1)
	if next == nil {
		t.Fatal("deduction table not loaded")
	}
	if err := e.PloyDeduce(r, id); err != nil {
		t.Fatal(err)
	}
	p, _ = ployRead(r)
	if p[id][1] != 40-next.N("cost") || Get(r, Key(23122, id)) != 1 || Get(r, Key(16122, id)) != next.N("ploy_lv") {
		t.Fatal("deduction costs", p[id])
	}
	count := 0
	if err := e.PloyEffects(r, func(effect, arg, value int64) error { count++; return nil }); err != nil || count < 5 {
		t.Fatal("deduction/resonance effects absent", count, err)
	}
	r.Set(Key(23122, id), 999)
	before, _ := json.Marshal(r)
	if err := e.PloyDeduce(r, id); err == nil {
		t.Fatal("deduce beyond curve")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("deduction refusal changed role")
	}
}
func TestPloyNormalProgressionCollectionResonanceAndPower(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	e.PloyDaily(r)
	if err := e.PloyResonance(r); err == nil {
		t.Fatal("resonance without slot studies")
	}
	for _, slot := range e.Config.Tables["PloySmallType"] {
		var id int64
		for _, p := range e.Config.Tables["Ploy"] {
			if p.N("childType") == slot.N("tid") && e.ployNormal(p.N("tid")) {
				id = p.N("tid")
				break
			}
		}
		if id == 0 {
			t.Fatal("missing slot strategy")
		}
		if err := e.GrantPloy(r, NewAward(), id, 1); err != nil {
			t.Fatal(err)
		}
		if err := e.PloyEquip(r, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.PloyResonance(r); err != nil || Get(r, 15122) != 2 {
		t.Fatal(err)
	}
	if err := e.PloyResonance(r); err == nil {
		t.Fatal("resonance threshold skipped")
	}
	for _, raw := range e.Config.Get("PloyIllustrate", 1).A("combine") {
		if err := e.GrantPloy(r, NewAward(), gameconfig.Number(raw), 1); err != nil {
			t.Fatal(err)
		}
	}
	before, err := e.PloyPower(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.PloyIllustrate(r, 1, 1); err != nil {
		t.Fatal(err)
	}
	after, err := e.PloyPower(r)
	if err != nil || after <= before {
		t.Fatal("collection power", before, after, err)
	}
	if err := e.PloyIllustrate(r, 1, 1); err == nil {
		t.Fatal("duplicate collection upgrade")
	}
	if err := e.PloyIllustrate(r, 1, 2); err == nil {
		t.Fatal("collection level not owned")
	}
}
