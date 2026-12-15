package battle

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestDeterministicCombatAndLimits(t *testing.T) {
	c, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	a := Team{HP: 10000, Attack: 1000, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 100, Level: 1, HP: 10000, MaxHP: 10000}}}
	b := Team{HP: 1000, Attack: 10, Giants: []Giant{{Tid: 102002, Slot: 1, Skill: 900, Level: 1, HP: 1000, MaxHP: 1000}}}
	x, err := Run(c, a, b, 7)
	if err != nil || !x.Win {
		t.Fatalf("strong side failed: %v %v", x.Win, err)
	}
	y, err := Run(c, a, b, 7)
	if err != nil || x.Report != y.Report {
		t.Fatal("seed did not reproduce report")
	}
	z, err := Run(c, b, a, 7)
	if err != nil || z.Win {
		t.Fatal("weak side incorrectly won")
	}
	var report Report
	if err = json.Unmarshal([]byte(x.Report), &report); err != nil || len(report.Items) == 0 || report.Fighters[0].HP != 10000 {
		t.Fatal("invalid initial report snapshot")
	}
	a.Attack = 1
	a.HP = 1000000
	a.Giants[0].Skill = 1
	b = a
	x, err = Run(c, a, b, 1)
	if err != nil || x.Round != 50 || x.Win {
		t.Fatal("round cap did not end as defender victory")
	}
	a.HP = -1
	if _, err = Run(c, a, b, 1); err == nil {
		t.Fatal("negative HP accepted")
	}
}
func TestArmyPowerMatchesClient(t *testing.T) {
	a := []Army{{Type: 1, Count: 10, Power: 1, Restricts: 4, RestrictRate: 200}}
	b := []Army{{Type: 4, Count: 5, Power: 1}}
	if got := ArmyPower(a, b, 300, 100); got != 17 {
		t.Fatalf("expected ceil(1.5*(10+5*0.2))=17, got %v", got)
	}
	if got := ArmyPower(a, b, 0, 0); got != 11 {
		t.Fatalf("zero giant power: %v", got)
	}
}
