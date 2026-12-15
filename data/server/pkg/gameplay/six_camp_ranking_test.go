package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampRankingSixRealGuildsAndBoundary(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC) }}
	world := &storage.Role{ID: 99, Account: "rank-world", Attributes: map[string]any{}}
	unions := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	players := map[string]*storage.Role{}
	for id := int64(1); id <= 7; id++ {
		account := fmt.Sprint("ranking-unit-", id)
		r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), 1)
		players[account] = r
		unions.Guilds[id] = &UnionData{ID: id, Leader: id, Members: map[int64]UnionMember{id: {ID: id, Account: account}}}
	}
	if err = writePrivate(world, "unions", unions); err != nil {
		t.Fatal(err)
	}
	actor := players["ranking-unit-1"]
	if _, err = e.SixCampBase(world, actor, "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); err != nil {
		t.Fatal(err)
	}
	metrics, err := e.SixCampGroupMetrics(world, 1)
	if err != nil {
		t.Fatal(err)
	}
	ranks := map[int64]bool{}
	for id := int64(1); id <= 6; id++ {
		out, er := e.SixCampUnionRank(world, actor, players, gameconfig.Row{"activityId": 812, "unionId": id})
		if er != nil {
			t.Fatal(er)
		}
		rows := out.(map[string]any)["infoList"].([]any)
		r := gameconfig.Row(rows[0].(map[string]any))
		if len(rows) != 1 || r.N("rank") != metrics[id].Rank || r.N("cityScore") != metrics[id].Force || r.N("memberBattleScore") != 0 {
			t.Fatal(r)
		}
		ranks[r.N("rank")] = true
	}
	if len(ranks) != 6 {
		t.Fatal("duplicate positions", ranks)
	}
	if _, err = e.SixCampUnionRank(world, actor, players, gameconfig.Row{"activityId": 812, "unionId": 7}); !IsRefusal(err) {
		t.Fatal("cross-group accepted", err)
	}
	delete(players, "ranking-unit-2")
	if _, err = e.SixCampUnionRank(world, actor, players, gameconfig.Row{"activityId": 812, "unionId": 2}); err != ErrUnionParticipants {
		t.Fatal("missing authoritative participant accepted", err)
	}
}
