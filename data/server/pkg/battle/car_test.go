package battle

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestCarPassiveUsesConfiguredCooldown(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	a := Team{CarTid: 6, HP: 1000000, Attack: 100, Giants: []Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}, Skills: []ExtraSkill{{Tid: 110000, Level: 1, Passive: true}}}
	b := Team{HP: 1000000, Attack: 100, Giants: []Giant{{Tid: 102002, Slot: 1, Skill: 1, Level: 1}}}
	result, err := Run(cfg, a, b, 1)
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err = json.Unmarshal([]byte(result.Report), &report); err != nil {
		t.Fatal(err)
	}
	var rounds []int64
	var round int64
	for _, item := range report.Items {
		if gameconfig.Number(item[0]) == 0 {
			round = gameconfig.Number(item[1])
		}
		if len(item) > 3 && gameconfig.Number(item[0]) == 1 && gameconfig.Number(item[3]) == 110020 {
			rounds = append(rounds, round)
		}
	}
	want := []int64{1, 5, 9, 13, 17}
	if len(rounds) != len(want) {
		t.Fatalf("car repeated passive installation: %v", rounds)
	}
	for i, v := range want {
		if rounds[i] != v {
			t.Fatalf("car cooldown: %v", rounds)
		}
	}
	if report.Fighters[0].CarTid != 6 {
		t.Fatal("report lost car appearance")
	}
}
