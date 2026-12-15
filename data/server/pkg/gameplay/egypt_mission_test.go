package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func egyptMissionRole() *storage.Role {
	r := egyptSoldierRole()
	r.Set(Key(2004, 2048), 1)
	r.Set(Key(20113, 801), 1)
	r.Set(Key(38113, 801), 20)
	r.Set(Key(20113, 804), 1)
	r.Set(Key(21113, 804), 1)
	r.Set(Key(38113, 804), 5)
	for _, pair := range [][3]int64{{809, 501, 300}, {810, 601, 20}, {811, 701, 80}} {
		r.Set(Key(20113, pair[0]), 1)
		if pair[0] == 809 {
			r.Set(Key(20113, 809), 2)
		}
		kind := pair[1] / 100
		r.Set(Key(24113, kind), pair[1])
		r.Set(Key(38113, pair[0]), pair[2])
	}
	return r
}

func TestEgyptMissionRealMovementBattleRewardAndSkill(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptMissionRole()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.EgyptSync(r))
	if Get(r, 1120) != 1 || Get(r, 5120) != 1 || Get(r, Key(2120, 1)) == 0 {
		t.Fatal("chapter initialization")
	}
	for _, q := range [][2]int64{{286, 1}, {8, 1}, {2, 4}} {
		if err := e.MoveEgyptMission(r, q[0], q[1]); !IsRefusal(err) {
			t.Fatal("illegal map movement", q, err)
		}
	}
	if err := e.SwitchEgyptMissionChapter(r, 2); !IsRefusal(err) {
		t.Fatal("chapter skip", err)
	}
	before, err := e.EgyptProps(r, 804)
	must(err)
	for _, pair := range [][2]int64{{2, 1}, {3, 2}, {4, 3}, {5, 4}} {
		must(e.MoveEgyptMission(r, pair[0], pair[1]))
		if err := e.ArriveEgyptMission(r); !IsRefusal(err) {
			t.Fatal("early arrival", err)
		}
		*now = now.Add(2 * time.Second)
		must(e.ArriveEgyptMission(r))
		if pair[0] != 4 {
			fight, err := readPrivate[*egyptMissionFight](r, egyptMissionFightKey)
			must(err)
			if fight == nil || !fight.Won || fight.MyPower <= fight.EnemyPower {
				t.Fatal("real server-owned battle comparison", fight)
			}
			if err = e.FinishEgyptMissionFight(r); !IsRefusal(err) {
				t.Fatal("early fight settlement", err)
			}
			if pair[0] == 2 {
				must(e.SummonEgypt(r, []EgyptSummonEntry{{809, 2}}))
			}
			*now = now.Add(3 * time.Second)
			if pair[0] == 2 {
				must(e.SettleEgyptSummons(r, []int64{809}, false))
			}
			must(e.FinishEgyptMissionFight(r))
			must(e.FinishEgyptMissionFight(r))
			if pair[0] == 2 && Get(r, Key(38113, 809)) != 242 {
				t.Fatal("reinforcements changed captured battle casualties")
			}
		}
		if Get(r, Key(2120, pair[0])) == 0 {
			t.Fatal("victory did not own tile")
		}
	}
	if Get(r, Key(3120, 1)) == 0 {
		t.Fatal("boss did not conquer area")
	}
	for id := int64(1); id <= 8; id++ {
		if Get(r, Key(2120, id)) == 0 {
			t.Fatal("multi-tile boss occupation", id)
		}
	}
	got, err := e.ClaimEgyptMissionTiles(r)
	must(err)
	if len(got.IDs) == 0 || Get(r, Key(13005, 110271)) != 10 || Get(r, Key(13005, 110206)) != 5 {
		t.Fatal("real area rewards", got)
	}
	again, err := e.ClaimEgyptMissionTiles(r)
	must(err)
	if len(again.IDs) != 0 {
		t.Fatal("tile rewards replayed")
	}
	a, err := e.ClaimEgyptMissionAchievement(r, 1)
	must(err)
	if len(a.IDs) == 0 || Get(r, Key(13005, 122121)) != 1 {
		t.Fatal("achievement actual rune bag", a)
	}
	again, err = e.ClaimEgyptMissionAchievement(r, 1)
	must(err)
	if len(again.IDs) != 0 {
		t.Fatal("achievement replay")
	}
	if _, err = e.UseItem(r, 122121, 1, nil, nil); err != nil {
		t.Fatal("mission rune bag unusable", err)
	}
	after, err := e.EgyptProps(r, 804)
	must(err)
	if after[415] <= before[415] {
		t.Fatal("conquered area did not affect real production", before, after)
	}
	wood := Get(r, Key(13005, 122002))
	*now = now.Add(10 * time.Second)
	must(e.EgyptSync(r))
	if Get(r, Key(13005, 122002))-wood != int64(after[415]*10) {
		t.Fatal("conquest production effect is cosmetic")
	}
	encoded, err := json.Marshal(r)
	must(err)
	var loaded storage.Role
	must(json.Unmarshal(encoded, &loaded))
	must(e.EgyptSync(&loaded))
	snapshot, err := json.Marshal(&loaded)
	must(err)
	if !reflect.DeepEqual(encoded, snapshot) {
		t.Fatal("reopen changed mission awards, ownership or timers")
	}
}

func TestEgyptMissionDefeatAndChapterGuards(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptMissionRole()
	r.Set(Key(38113, 809), 1)
	r.Set(Key(38113, 810), 0)
	r.Set(Key(38113, 811), 0)
	if err := e.MoveEgyptMission(r, 2, 1); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(2 * time.Second)
	if err := e.ArriveEgyptMission(r); err != nil {
		t.Fatal(err)
	}
	fight, err := readPrivate[*egyptMissionFight](r, egyptMissionFightKey)
	if err != nil || fight == nil || fight.Won {
		t.Fatal("weak army falsely wins", fight, err)
	}
	*now = now.Add(3 * time.Second)
	if err = e.FinishEgyptMissionFight(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 809)) != 0 || Get(r, Key(2120, 2)) != 0 || Get(r, 5120) != 1 {
		t.Fatal("defeat granted tile or retained defeated army")
	}
	a, err := e.ClaimEgyptMissionTiles(r)
	if err != nil || len(a.IDs) != 0 {
		t.Fatal("defeat fabricated rewards", a, err)
	}
	r.Set(Key(15120, 1), true)
	if err = e.SwitchEgyptMissionChapter(r, 2); err != nil {
		t.Fatal("completed chapter cannot switch", err)
	}
	if Get(r, 1120) != 2 || Get(r, 5120) != 286 || Get(r, Key(2120, 286)) == 0 {
		t.Fatal("next chapter checkpoint")
	}
	if err = e.MoveEgyptMission(r, 2, 1); !IsRefusal(err) {
		t.Fatal("cross chapter movement", err)
	}
}
