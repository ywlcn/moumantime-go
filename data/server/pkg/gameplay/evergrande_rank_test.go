package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestEvergrandeNativeRankFrozenAwardsAndNPCIsolation(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1800000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	begin, end, _ := e.activityPeriod()
	now = begin + 100
	world := &storage.Role{ID: 9000000000865, Account: "world", Attributes: map[string]any{}}
	unions := &storage.Role{ID: 9000000000003, Account: "unions", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{}
	registry := UnionRegistry{Guilds: map[int64]*UnionData{}}
	for i := int64(1); i <= 2; i++ {
		account := string(rune('a' + i))
		r := &storage.Role{ID: i, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 6000), 1)
		r.Set(1061, 1)
		r.Set(7001, account)
		roles[account] = r
		registry.Guilds[i] = &UnionData{ID: i, ServerID: 1, Name: account, Leader: i, Members: map[int64]UnionMember{i: {ID: i, Account: account, Job: 1}}}
		if err := writePrivate(r, "evergrande:local-business:865", &evergrandeBusiness{Begin: begin, Peak: i * 10000}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writePrivate(unions, "evergrande:union-snapshot:865", EvergrandeUnionSnapshot{Begin: begin, LockedAt: begin, Registry: registry}); err != nil {
		t.Fatal(err)
	}
	auction := &evergrandeLocalAuction{Begin: begin, End: end, Rounds: map[int64]*evergrandeLocalRound{1: {Begin: begin, End: begin + 50, Lands: []evergrandeLocalLand{{Config: 101, Bids: []evergrandeLocalBid{{Player: 1, Union: 1, Price: 100, Account: "b"}}}, {Config: 104, Bids: []evergrandeLocalBid{{Player: 2, Union: 2, Price: 100, Account: "c"}}}}}}}
	if err := writePrivate(world, "evergrande:local-auction:865", auction); err != nil {
		t.Fatal(err)
	}
	actor := roles["b"]
	for _, tid := range []int64{1101, 1102} {
		out, err := e.LocalEvergrandeRank(world, unions, actor, roles, tid, "list", nil)
		if err != nil {
			t.Fatal(err)
		}
		got := out.(*ActivityRankListResult)
		want := int64(2)
		if tid == 1102 {
			want = 1
		}
		if got.RankMsg.MyRank != want {
			t.Fatal(tid, got)
		}
		var list struct{ RankInfo []any }
		if err = json.Unmarshal([]byte(got.RankMsg.RankList), &list); err != nil || len(list.RankInfo) != 30 {
			t.Fatal(tid, err, len(list.RankInfo))
		}
		if _, err = e.LocalEvergrandeRank(world, unions, actor, roles, tid, "getCommonRankReward", nil); !IsRefusal(err) {
			t.Fatal("early reward", err)
		}
	}
	now = end + 1
	if _, err := e.LocalEvergrandeRank(world, unions, actor, roles, 1101, "getCommonRankReward", nil); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) != 60 {
		t.Fatal("wrong personal tier")
	}
	if _, err := e.LocalEvergrandeRank(world, unions, actor, roles, 1102, "getCommonRankReward", nil); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) != 160 {
		t.Fatal("independent union award missing")
	}
	// Changed later state cannot rewrite the frozen standings or claim identity.
	if err := writePrivate(actor, "evergrande:local-business:865", &evergrandeBusiness{Begin: begin, Peak: 9999999}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(actor)
	var reopen storage.Role
	if err := json.Unmarshal(raw, &reopen); err != nil {
		t.Fatal(err)
	}
	roles[actor.Account] = &reopen
	state, err := e.LocalEvergrandeRank(world, unions, &reopen, roles, 1101, "rankState", nil)
	if err != nil || state.(map[string]any)["myRank"] != int64(2) || state.(map[string]any)["reward"] != true {
		t.Fatal(state, err)
	}
	if _, err = e.LocalEvergrandeRank(world, unions, &reopen, roles, 1101, "getCommonRankReward", nil); !IsRefusal(err) {
		t.Fatal("duplicate reward", err)
	}
	outsider := &storage.Role{ID: 3, Account: "outside", Attributes: map[string]any{}}
	outsider.Set(Key(2004, 6000), 1)
	outsider.Set(1061, 1)
	if _, err = e.LocalEvergrandeRank(world, unions, outsider, roles, 1102, "getCommonRankReward", nil); !IsRefusal(err) {
		t.Fatal("outsider received union reward")
	}
}
