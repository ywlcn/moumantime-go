package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestOneKeyTeamLockedEmptySlotsAndBattle(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 29)
	slots, ids := []int64{}, []int64{}
	owned := []int64{102001, 102002, 102003, 102004}
	for _, id := range owned {
		r.Set(Key(1022, id), 1)
		r.Set(Key(2022, id), 30)
	}
	for _, slot := range cfg.Tables["GiantTeam"] {
		if slot.N("type") != 0 {
			continue
		}
		slots = append(slots, slot.N("tid"))
		id := int64(0)
		if len(ids) < len(owned) {
			id = owned[len(ids)]
		}
		ids = append(ids, id)
	}
	if err = e.SetCombatTeam(r, slots, ids); err != nil {
		t.Fatal("25-slot client payload", err)
	}
	own, enemy, err := e.configuredGiantListTeams(r, gameconfig.Row{"giant_list": []any{int64(102014)}, "power": int64(5500)})
	if err != nil {
		t.Fatal(err)
	}
	if len(own.Giants) != 4 {
		t.Fatal("formation absent from combat")
	}
	result, err := battle.Run(cfg, own, enemy, 10)
	if err != nil {
		t.Fatal(err)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(result.Report), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Fighters[0].Giants) != 4 {
		t.Fatal("battle report formation")
	}
	for i, g := range report.Fighters[0].Giants {
		if g.Tid != owned[i] || g.Slot != slots[i] {
			t.Fatal("battle order differs")
		}
	}
	before, _ := json.Marshal(r)
	bad := append([]int64(nil), ids...)
	bad[24] = 102004
	bad[3] = 0
	if err = e.SetCombatTeam(r, slots, bad); err == nil {
		t.Fatal("locked occupied slot accepted")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("invalid team partially wrote")
	}
	bad = append([]int64(nil), ids...)
	bad[1] = bad[0]
	if err = e.SetCombatTeam(r, slots, bad); err == nil {
		t.Fatal("duplicate giant accepted")
	}
	bad = make([]int64, len(ids))
	if err = e.SetCombatTeam(r, slots, bad); err != nil {
		t.Fatal("full clear", err)
	}
}
