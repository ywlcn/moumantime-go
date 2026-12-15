package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestYanFireNativeRankListActualScores(t *testing.T) {
	e := ployTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+36*3600, 0)
	e.Now = func() time.Time { return now }
	actor := &storage.Role{ID: 11, Account: "yan-native", Attributes: map[string]any{}}
	actor.Set(Key(2004, 5038), 1)
	world := &storage.Role{ID: 99, Account: "world", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{actor.Account: actor}
	rows := func(out *ActivityRankListResult) []map[string]any {
		t.Helper()
		var data struct {
			RankInfo []map[string]any `json:"rankInfo"`
		}
		if err := json.Unmarshal([]byte(out.RankMsg.RankList), &data); err != nil {
			t.Fatal(err)
		}
		return data.RankInfo
	}
	for kind := int64(1601); kind <= 1605; kind++ {
		camp := int64(0)
		if kind == 1602 || kind == 1604 {
			camp = 1
		}
		out, err := e.YanFireRankList(world, actor, roles, kind, camp)
		if err != nil || out == nil {
			t.Fatal(kind, err)
		}
		if len(rows(out)) != 0 || out.RankMsg.MyRank != 0 {
			t.Fatal("invented participant", kind)
		}
	}
	roster := &YanFireWorld{Period: start, Unions: map[int64]*YanFireUnion{7: {ID: 7, Camp: 1, Members: map[int64]UnionMember{11: {ID: 11, Account: actor.Account}}}}}
	if err := writePrivate(world, yanFireKey, roster); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(world, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{7: {ID: 7, Name: "真实联盟", Leader: 11, Members: roster.Unions[7].Members}}}); err != nil {
		t.Fatal(err)
	}
	b, err := e.yanFireBattle(world, start)
	if err != nil {
		t.Fatal(err)
	}
	yanFireCombat(b).Scores[11] = 37
	if err = writePrivate(world, yanFireBattleKey, b); err != nil {
		t.Fatal(err)
	}
	actor.Set(Key(55099, e.Config.Tables["SoldierType"][0].N("tid")), 91)
	for kind := int64(1601); kind <= 1605; kind++ {
		camp := int64(0)
		if kind == 1602 || kind == 1604 {
			camp = 1
		}
		out, err := e.YanFireRankList(world, actor, roles, kind, camp)
		if err != nil {
			t.Fatal(kind, err)
		}
		want := "37"
		if kind == 1605 {
			want = "91"
		}
		if len(rows(out)) != 1 || out.RankMsg.MyRank != 1 || out.RankMsg.MyValue != want {
			t.Fatalf("kind %d: %+v", kind, out)
		}
		if kind == 1603 && rows(out)[0]["campId"] != float64(1) {
			t.Fatal("camp field missing")
		}
	}
	out, err := e.YanFireRankList(world, actor, roles, 1604, 2)
	if err != nil || len(rows(out)) != 0 || out.RankMsg.MyRank != 0 {
		t.Fatal("cross-camp leak", err)
	}
	for _, bad := range [][2]int64{{1601, 1}, {1602, 0}, {1604, 4}, {1605, 1}, {1606, 0}} {
		if _, err = e.YanFireRankList(world, actor, roles, bad[0], bad[1]); !IsRefusal(err) {
			t.Fatal("bad request", bad)
		}
	}
	if _, err = e.YanFireRankList(world, actor, nil, 1605, 0); err != ErrUnionParticipants {
		t.Fatal("missing true participant", err)
	}
	raw, _ := json.Marshal(world)
	restored := &storage.Role{}
	if err = json.Unmarshal(raw, restored); err != nil {
		t.Fatal(err)
	}
	after, err := e.YanFireRankList(restored, actor, roles, 1601, 0)
	if err != nil || after.RankMsg.MyValue != "37" {
		t.Fatal("reload lost rank", err)
	}
}

func TestSixCampPeakNativePreviewAlias(t *testing.T) {
	e := ployTestEngine(t)
	actor := &storage.Role{ID: 1, Account: "peak-alias", Attributes: map[string]any{}}
	actor.Set(Key(2004, sixCampCatalogUnlock(815)), 1)
	world := &storage.Role{ID: 2, Account: "world", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{actor.Account: actor}
	var previous *ActivityRankListResult
	for _, partition := range []int64{0, 147, 227} {
		out, err := e.SixCampPeakRankList(world, actor, roles, gameconfig.Row{"activityId": 815, "rankType": 2, "bigRankType": partition})
		if err != nil {
			t.Fatal(err)
		}
		if previous != nil && !reflect.DeepEqual(out, previous) {
			t.Fatal("alias changed rankings")
		}
		previous = out
	}
	for _, bad := range [][2]int64{{1, 0}, {2, 999}, {3, 0}} {
		if _, err := e.SixCampPeakRankList(world, actor, roles, gameconfig.Row{"activityId": 815, "rankType": bad[0], "bigRankType": bad[1]}); !IsRefusal(err) {
			t.Fatal("bad alias accepted", bad)
		}
	}
}
