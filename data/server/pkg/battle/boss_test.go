package battle

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestBossReportDamageAndBoundedRounds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	a := Team{RoleID: 10000000001, Name: "Boss test", HP: 10000000, Attack: 100000, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	b := Team{BossTid: 1, HP: 1975024665075, Attack: 52000, Giants: []Giant{}}
	x, err := Run(cfg, a, b, 1)
	if err != nil {
		t.Fatal(err)
	}
	if x.Type != 3 || x.Damage <= 0 || x.Round > 50 {
		t.Fatalf("invalid boss result %+v", x)
	}
	var report Report
	if err = json.Unmarshal([]byte(x.Report), &report); err != nil {
		t.Fatal(err)
	}
	if report.Fighters[1].BossTid != 1 || len(report.Fighters[1].Giants) != 0 || report.Fighters[0].RoleID != a.RoleID {
		t.Fatal("boss presentation fields missing")
	}
	var sum int64
	for _, item := range report.Items {
		if len(item) > 3 && gameconfig.Number(item[0]) == 3 && gameconfig.Number(item[2]) == 1 {
			sum += gameconfig.Number(item[3])
		}
	}
	if sum != x.Damage {
		t.Fatalf("damage differs from report: %d != %d", sum, x.Damage)
	}
	if _, err = Run(cfg, b, a, 1); err == nil {
		t.Fatal("boss allowed as attacker")
	}
}
