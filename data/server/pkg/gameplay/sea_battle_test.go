package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeaFightConservesCargoAndLocksSnapshot(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Attributes: map[string]any{}}
	newRole := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Attributes: map[string]any{}}
		r.Set(5001, 29)
		r.Set(1061, 1)
		r.Set(3061, now.Unix()-86400*30)
		r.Set(Key(2004, 6141), 1)
		r.Set(Key(1022, 102001), 1)
		return r
	}
	defender, attacker := newRole(100), newRole(200)
	if err = e.SetSeaTeam(defender, 5, []int64{501}, []int64{102001}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaWorld(shared, defender, "trade", gameconfig.Row{"slotId": 1, "teamType": 5}); err != nil {
		t.Fatal(err)
	}
	s, _ := seaState(defender)
	ship := s.Ships[1]
	original := map[int64]int64{}
	for i, id := range ship.AwardData.IDs {
		original[id] = ship.AwardData.Counts[i]
	}
	args := gameconfig.Row{"uuid": ship.UUID, "teamType": 5}
	attacker.Set(Key(1024, 1), 102001)
	attacker.Set(Key(10022, 102001), 1000000000)
	attacker.Set(Key(11022, 102001), 1000000000)
	for i := 0; i < 2; i++ {
		out, er := e.SeaFight(shared, attacker, defender, args)
		if er != nil {
			t.Fatal(er)
		}
		if !out.(map[string]any)["fightResult"].(battle.Result).Win {
			t.Fatal("strong attacker lost")
		}
	}
	if _, err = e.SeaFight(shared, attacker, defender, args); !IsRefusal(err) {
		t.Fatal("over robbed", err)
	}
	s, _ = seaState(defender)
	if s.Ships[1].BattleNum != 2 || len(s.Battles) != 2 || Get(attacker, 2309) != 2 {
		t.Fatal("battle counters/history")
	}
	for i, id := range s.Ships[1].AwardData.IDs {
		if original[id] != s.Ships[1].AwardData.Counts[i]+Get(attacker, id) {
			t.Fatal("nonconserving cargo", id)
		}
	}
	if _, err = e.SeaFight(shared, attacker, attacker, args); !IsRefusal(err) {
		t.Fatal("self robbery")
	}
	now = time.UnixMilli(ship.EndTime)
	out, err := e.SeaWorld(shared, defender, "getReward", gameconfig.Row{"slotId": 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["battleList"].([]SeaBattle)) != 2 {
		t.Fatal("claim missing lost cargo history")
	}
	for id, n := range original {
		if Get(defender, id)+Get(attacker, id) != n {
			t.Fatal("claim did not preserve loss", id)
		}
	}
}
