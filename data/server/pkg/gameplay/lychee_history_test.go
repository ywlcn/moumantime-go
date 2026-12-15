package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLycheeHistoryRetentionPreservesTotalsAndSeparatesRounds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Constants["LYCHEE_LOG_MAX_COUNT"] = int64(2)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(10000, 0) }}
	world := &storage.Role{Attributes: map[string]any{}}
	unions := &storage.Role{Attributes: map[string]any{}}
	actor := &storage.Role{ID: 7, Attributes: map[string]any{}}
	actor.Set(1061, 1)
	if err = writePrivate(unions, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Name: "甲"}, 20: {ID: 20, Name: "乙"}}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err = e.lycheeRecordFight(world, unions, actor, 100, 10, 20, map[string]any{"win": true, "addCnt": int64(250), "decCnt": int64(500)}); err != nil {
			t.Fatal(err)
		}
	}
	ledger, err := ReadLycheeHistory(world)
	if err != nil {
		t.Fatal(err)
	}
	rr := ledger.Servers[1]
	if len(rr.Attack[10]) != 2 || len(rr.Defend[20]) != 2 || rr.Totals[10][20][7].Gain != 750 || rr.Totals[10][20][7].Loss != 1500 {
		t.Fatal("retention lost totals", rr)
	}
	if rr.Attack[10][1].UnionName != "甲" || rr.Attack[10][1].TargetUnionName != "乙" {
		t.Fatal("actual names not saved")
	}
	actor.Set(1061, 2)
	if err = e.lycheeRecordFight(world, unions, actor, 100, 10, 20, map[string]any{"win": false, "addCnt": int64(0), "decCnt": int64(0)}); err != nil {
		t.Fatal(err)
	}
	actor.Set(1061, 1)
	if err = e.lycheeRecordFight(world, unions, actor, 200, 10, 20, map[string]any{"win": false, "addCnt": int64(0), "decCnt": int64(0)}); err != nil {
		t.Fatal(err)
	}
	ledger, err = ReadLycheeHistory(world)
	if err != nil {
		t.Fatal(err)
	}
	if ledger.Servers[1].Start != 200 || len(ledger.Servers[1].Attack[10]) != 1 || ledger.Servers[1].Totals[10][20][7].Gain != 0 || ledger.Servers[2].Start != 100 {
		t.Fatal("round/server not separated")
	}
}
