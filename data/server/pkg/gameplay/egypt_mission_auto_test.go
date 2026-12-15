package gameplay

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestEgyptMissionAutoTrialRealBattleRecordsExpiryAndReopen(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptMissionRole()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := e.SetEgyptAutoFight(r, true); !IsRefusal(err) {
		t.Fatal("unqualified automatic battle", err)
	}
	must(e.TryEgyptAutoFight(r))
	until := Get(r, Key(1096, 8))
	if until != e.Sec()+86400 || Get(r, 20120) == 0 || Get(r, Key(3096, 8)) == 0 || Get(r, Key(2096, 8)) != 0 {
		t.Fatal("trial shape or fabricated permanent privilege")
	}
	*now = now.Add(time.Hour)
	must(e.TryEgyptAutoFight(r))
	if Get(r, Key(1096, 8)) != until {
		t.Fatal("trial replay extended time")
	}
	must(e.SetEgyptAutoFight(r, true))
	must(e.MoveEgyptMission(r, 2, 1))
	*now = now.Add(2 * time.Second)
	must(e.ArriveEgyptMission(r))
	must(e.SetEgyptAutoFight(r, false))
	*now = now.Add(3 * time.Second)
	must(e.FinishEgyptMissionFight(r))
	if Get(r, 21120) != 1 || Get(r, Key(22120, 5)) != 60 || Get(r, Key(22120, 6)) != 4 || Get(r, Key(22120, 7)) != 16 {
		t.Fatal("captured automatic losses erased by stop")
	}
	if _, err := e.ClaimEgyptMissionTiles(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(23120, 122002)) != 20000 || Get(r, Key(23120, 110208)) != 10 || Get(r, Key(23120, Key(13005, 122002))) != 0 {
		t.Fatal("automatic award uses wrong raw item index")
	}
	encoded, err := json.Marshal(r)
	must(err)
	var loaded = *r
	must(json.Unmarshal(encoded, &loaded))
	must(e.EgyptSync(&loaded))
	after, err := json.Marshal(&loaded)
	must(err)
	if !reflect.DeepEqual(encoded, after) {
		t.Fatal("reopen changed automatic trial or battle record")
	}
	wood := Get(r, Key(13005, 122002))
	soldiers := Get(r, Key(38113, 809))
	must(e.ClearEgyptAutoRecord(r))
	must(e.ClearEgyptAutoRecord(r))
	if Get(r, 21120) != 0 || Get(r, Key(22120, 5)) != 0 || Get(r, Key(23120, 122002)) != 0 || Get(r, Key(13005, 122002)) != wood || Get(r, Key(38113, 809)) != soldiers || Get(r, Key(2120, 2)) == 0 {
		t.Fatal("clear record changed authority")
	}
	must(e.SetEgyptAutoFight(r, true))
	*now = time.Unix(until, 0).UTC()
	must(e.EgyptSync(r))
	if Get(r, 18120) != 0 || Get(r, Key(3096, 8)) != 0 {
		t.Fatal("expired trial retained auto permission")
	}
	must(e.TryEgyptAutoFight(r))
	if Get(r, Key(1096, 8)) != until {
		t.Fatal("expired trial replay")
	}
	if err = e.SetEgyptAutoFight(r, true); !IsRefusal(err) {
		t.Fatal("expired auto enabled", err)
	}
	r.Set(Key(2096, 4), true)
	must(e.SetEgyptAutoFight(r, true))
	if Get(r, Key(3096, 4)) == 0 {
		t.Fatal("existing permanent authority ignored")
	}
}

func TestEgyptMissionAutoClearDoesNotDiscardPendingAwards(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptMissionRole()
	for _, fn := range []func() error{func() error { return e.TryEgyptAutoFight(r) }, func() error { return e.SetEgyptAutoFight(r, true) }, func() error { return e.MoveEgyptMission(r, 2, 1) }} {
		if err := fn(); err != nil {
			t.Fatal(err)
		}
	}
	*now = now.Add(2 * time.Second)
	if err := e.ArriveEgyptMission(r); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(3 * time.Second)
	if err := e.FinishEgyptMissionFight(r); err != nil {
		t.Fatal(err)
	}
	if err := e.ClearEgyptAutoRecord(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(10120, 2)) == 0 {
		t.Fatal("record clear discarded unclaimed loot")
	}
	if _, err := e.ClaimEgyptMissionTiles(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(23120, 122002)) != 20000 {
		t.Fatal("unclaimed real loot lost automatic source")
	}
}
