package gameplay

import (
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestLycheeBoostMotionStartEndAndArrival(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	start := int64(1792800000)
	boost := []LycheeSpeedBuff{{Type: 1, StartMs: (start + 60) * 1000, EndMs: (start + 120) * 1000, Value: 20, PlayerID: 1, ItemID: 170002}}
	for _, sec := range []int64{59, 60, 90, 120, 121, 180} {
		base, _ := e.LycheeRaceLine(1, 0, start, start+sec)
		got, er := e.lycheeRaceWithBoosts(1, 0, start, start+sec, boost)
		if er != nil {
			t.Fatal(er)
		}
		want := float64(max(int64(0), min(sec, 120)-60) * 20)
		if got["distance"].(float64)-base["distance"].(float64) != want {
			t.Fatal("start/end interval error", sec, got, base, want)
		}
	}
	slow := []LycheeSpeedBuff{{Type: 2, StartMs: start * 1000, EndMs: (start + 100000) * 1000, Value: 900}}
	got, err := e.lycheeRaceWithBoosts(1, 0, start, start+60, slow)
	if err != nil || got["distance"] != float64(60) {
		t.Fatal("speed floor violated", got, err)
	}
	plain, _ := e.LycheeRaceLine(1, 0, start, start+48*3600)
	fast, _ := e.lycheeRaceWithBoosts(1, 0, start, start+48*3600, []LycheeSpeedBuff{{Type: 1, StartMs: start * 1000, EndMs: (start + 100000) * 1000, Value: 90}})
	if fast["endMs"].(int64) >= plain["endMs"].(int64) || fast["leftLyChee"].(int64) <= plain["leftLyChee"].(int64) {
		t.Fatal("boost does not change actual arrival/cargo", fast, plain)
	}
}
