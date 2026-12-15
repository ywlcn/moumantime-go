package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLycheeZeroCargoRankStillAwardsActualParticipants(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 22, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	actor := &storage.Role{ID: 1, Attributes: map[string]any{}}
	leader := &storage.Role{ID: 2, Attributes: map[string]any{}}
	for _, r := range []*storage.Role{actor, leader} {
		r.Set(1061, 1)
		r.Set(Key(2004, 6140), true)
		r.Set(1052, 10)
	}
	joined := now.Add(-40 * 24 * time.Hour).Unix()
	guild := &UnionData{ID: 10, Leader: 2, Created: joined, Members: map[int64]UnionMember{1: {ID: 1, Joined: joined}, 2: {ID: 2, Joined: joined}}}
	world, unions := &storage.Role{Attributes: map[string]any{}}, &storage.Role{Attributes: map[string]any{}}
	if err = writePrivate(unions, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{10: guild}}); err != nil {
		t.Fatal(err)
	}
	base, err := e.LycheeBaseData(world, unions, actor, []*storage.Role{actor, leader})
	if err != nil {
		t.Fatal(err)
	}
	start := base.StageTimeList[base.Round-1] / 1000
	ledger := &LycheeSettlements{Servers: map[int64]map[int64]*LycheeSeasonResult{}}
	season := lycheeSeasonResult(ledger, 1, base.StageTimeList[0]/1000)
	season.Rounds[start] = &LycheeRoundResult{Start: start, Round: base.Round, Unions: map[int64]*LycheeUnionResult{10: {UnionID: 10, Group: base.GroupIndex, Rank: 1, Count: 0, Leader: 2, Members: map[int64]int64{1: joined, 2: joined}}}}
	if err = writePrivate(world, LycheeSettlementKey, ledger); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"getRankReward", "worship"} {
		if _, err = e.LycheeRank(world, unions, actor, []*storage.Role{actor, leader}, op, 3, 0, 0); err != nil {
			t.Fatal(op, err)
		}
	}
	if Get(actor, Key(13005, 101000)) != 11 {
		t.Fatal("final guild10 + worship1 reward missing")
	}
	for _, op := range []string{"getRankReward", "worship"} {
		if _, err = e.LycheeRank(world, unions, actor, []*storage.Role{actor, leader}, op, 3, 0, 0); !IsRefusal(err) {
			t.Fatal("duplicate", op, err)
		}
	}
}
