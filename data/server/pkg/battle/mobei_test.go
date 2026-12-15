package battle

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestMobeiPersistentHPEntry(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Index["FightSkill"][900001] = gameconfig.Row{"tid": int64(900001), "probability": int64(1000), "effect_list": []any{int64(900002)}}
	cfg.Index["FightEffect"][900002] = gameconfig.Row{"tid": int64(900002), "target": int64(1), "probability": []any{int64(1000), int64(0)}, "type": int64(3), "value": []any{int64(0), int64(0), int64(100), int64(0)}}
	a := Team{HP: 500, MaxHP: 1000, Attack: 1, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 900001, Level: 1, HP: 500, MaxHP: 1000}}}
	b := a
	r, err := RunPersistentHP(cfg, a, b, 7)
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err = json.Unmarshal([]byte(r.Report), &report); err != nil {
		t.Fatal(err)
	}
	if report.Fighters[0].HP != 500 || report.Fighters[0].MaxHP != 1000 || r.RemainingHP[0] != 1000 || r.RemainingHP[1] != 1000 {
		t.Fatal("persistent maximum or healing cap", r.RemainingHP, report.Fighters)
	}
	old, err := Run(cfg, a, b, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(old.Report), &report); err != nil {
		t.Fatal(err)
	}
	if report.Fighters[0].MaxHP != 500 || old.RemainingHP[0] != 500 {
		t.Fatal("legacy maximum changed")
	}
	a.HP = 1001
	if _, err = RunPersistentHP(cfg, a, b, 7); err == nil {
		t.Fatal("accepted current greater than maximum")
	}
}
