package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestMobeiCombatFrozenTeamRoundtrip(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	team := battle.Team{RoleID: 123, Name: "真实阵容", HP: 10000, MaxHP: 10000, Attack: 1000, Bonuses: map[int64]int64{105: 100}, EnemyBonuses: map[int64]int64{116: 50}, Skills: []battle.ExtraSkill{{Tid: 100, Level: 1, Passive: true}}, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 100, Level: 1, HP: 10000, MaxHP: 10000}}}
	saved := MobeiTeam{Team: team, Bonuses: team.Bonuses, EnemyBonuses: team.EnemyBonuses, Passives: []bool{true}}
	b, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var loaded MobeiTeam
	if err = json.Unmarshal(b, &loaded); err != nil {
		t.Fatal(err)
	}
	restored := mobeiRestore(loaded)
	if !reflect.DeepEqual(team, restored) {
		t.Fatal("frozen team lost internal combat fields")
	}
	enemy := battle.Team{HP: 1000, MaxHP: 1000, Attack: 10, Giants: []battle.Giant{{Tid: 102002, Slot: 1, Skill: 900, Level: 1, HP: 1000, MaxHP: 1000}}}
	before, err := battle.RunPersistentHP(cfg, team, enemy, 7)
	if err != nil {
		t.Fatal(err)
	}
	after, err := battle.RunPersistentHP(cfg, restored, enemy, 7)
	if err != nil {
		t.Fatal(err)
	}
	if before.Report != after.Report || before.RemainingHP != after.RemainingHP {
		t.Fatal("reopened snapshot changed combat")
	}
}
