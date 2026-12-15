package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSixCampNativeSettlementUnionRankAlias(t *testing.T) {
	e := ployTestEngine(t)
	actor := &storage.Role{ID: 1, Account: "rank-alias", Attributes: map[string]any{}}
	actor.Set(Key(2004, 1034), 1)
	shared := &storage.Role{ID: 2, Account: "rank-world", Attributes: map[string]any{}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Name: "联盟", Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: actor.Account}}}}}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	v, _, err := e.sixCampPrepare(shared)
	if err != nil {
		t.Fatal(err)
	}
	v.Unions[10] = &SixCampRegistration{UnionID: 10, Group: 1, Camp: 1}
	if err = writePrivate(shared, "six-camp:world", v); err != nil {
		t.Fatal(err)
	}
	players := map[string]*storage.Role{actor.Account: actor}
	expected, err := e.SixCampActivityRankList(shared, actor, players, 2, 147)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := e.SixCampActivityRankList(shared, actor, players, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("native alias changed standings")
	}
	for _, bad := range [][2]int64{{1, 0}, {3, 0}, {2, 999}} {
		if _, err = e.SixCampActivityRankList(shared, actor, players, bad[0], bad[1]); !IsRefusal(err) {
			t.Fatal("invalid partition accepted", bad)
		}
	}
}

func TestSixCampUnenteredReadIsEmptyButClaimRefused(t *testing.T) {
	e := ployTestEngine(t)
	for _, id := range []int64{812, 815, 859, 860, 861} {
		r := &storage.Role{ID: 1, Account: "unentered", Attributes: map[string]any{}}
		r.Set(Key(2004, sixCampCatalogUnlock(id)), 1)
		shared := &storage.Role{ID: 2, Account: "world", Attributes: map[string]any{}}
		players := map[string]*storage.Role{r.Account: r}
		for _, kind := range []int64{1, 2} {
			var out *ActivityRankListResult
			var err error
			switch id {
			case 812:
				out, err = e.SixCampActivityRankList(shared, r, players, kind, 147)
			case 815:
				out, err = e.SixCampPeakRankList(shared, r, players, gameconfig.Row{"activityId": id, "rankType": kind, "bigRankType": 227})
			default:
				p, _ := SixCampVariant(id)
				out, err = e.SixCampVariantActivityRankList(shared, r, players, gameconfig.Row{"activityId": id, "rankType": kind, "bigRankType": p.Kind})
			}
			if err != nil || out.RankMsg.MyValue != "0" || out.RankMsg.MyRank != 0 || out.RankMsg.RankList != `{"rankInfo":[]}` {
				t.Fatal("empty rank envelope", id, out, err)
			}
			switch id {
			case 812:
				_, err = e.SixCampRankReward(shared, r, players, kind, true)
			case 815:
				_, err = e.SixCampPeakRankReward(shared, r, players, "peakRankClaim", gameconfig.Row{"activityId": id, "rankType": kind})
			default:
				_, err = e.SixCampVariantRankReward(shared, r, players, id, kind, true)
			}
			if !IsRefusal(err) {
				t.Fatal("unearned claim accepted", id, err)
			}
		}
	}
}

func TestSixCampRankRewardSettlementFreezeReload(t *testing.T) {
	e := ployTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+140*3600, 0)
	e.Now = func() time.Time { return now }
	actor := &storage.Role{ID: 1, Account: "rank-award", Attributes: map[string]any{}}
	actor.Set(Key(2004, 1034), 1)
	actor.Set(Key(2005, 139002), 100)
	shared := &storage.Role{ID: 2, Account: "rank-world", Attributes: map[string]any{}}
	u := &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Name: "联盟", Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: actor.Account}}}}}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	v, _, err := e.sixCampPrepare(shared)
	if err != nil {
		t.Fatal(err)
	}
	v.Unions[10] = &SixCampRegistration{UnionID: 10, Group: 1, Camp: 1}
	v.EnteredUnion[1] = 10
	if err = writePrivate(shared, "six-camp:world", v); err != nil {
		t.Fatal(err)
	}
	players := map[string]*storage.Role{actor.Account: actor}
	if _, err = e.SixCampRankReward(shared, actor, players, 1, true); !IsRefusal(err) {
		t.Fatal("early award", err)
	}
	now = time.Unix(start+144*3600, 0)
	for _, kind := range []int64{1, 2} {
		if _, err = e.SixCampRankReward(shared, actor, players, kind, false); err != nil {
			t.Fatal(err)
		}
	}
	actor.Set(Key(2005, 139002), 9999)
	for _, kind := range []int64{1, 2} {
		list, err := e.SixCampActivityRankList(shared, actor, players, kind, 147)
		if err != nil || list.RankMsg.MyValue != "100" {
			t.Fatal("snapshot changed", err)
		}
		before := Get(actor, Key(13005, 101000))
		if _, err = e.SixCampRankReward(shared, actor, players, kind, true); err != nil {
			t.Fatal(err)
		}
		if Get(actor, Key(13005, 101000)) <= before {
			t.Fatal("award missing")
		}
	}
	raw, _ := json.Marshal(actor)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	players[actor.Account] = &restored
	for _, kind := range []int64{1, 2} {
		if _, err = e.SixCampRankReward(shared, &restored, players, kind, true); !IsRefusal(err) {
			t.Fatal("duplicate reload", err)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.SixCampRankReward(shared, &restored, players, 1, true); !IsRefusal(err) {
		t.Fatal("stale award", err)
	}
}
