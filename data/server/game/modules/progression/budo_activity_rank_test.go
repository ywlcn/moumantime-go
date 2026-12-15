package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestBudoActivityRankRegisteredRewards(t *testing.T) {
	f := newAstrologyFixture(t)
	f.now = time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC)
	f.mutate(func(r *storage.Role) error { r.Set(gameplay.Key(2004, 5070), 1); return nil })
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}).registerActivities(reg)
	begin := time.Date(2026, 10, 25, 16, 0, 0, 0, time.UTC).Unix()
	world := fmt.Sprintf("\x00system/budo/864/%d", 1)
	_, err := f.store.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000864, Account: world} }, func(r *storage.Role) error {
		b, err := json.Marshal(gameplay.BudoLocalTournament{Begin: begin, End: begin + 6*86400, ShowEnd: begin + 7*86400, Server: 1, Players: map[int64]*gameplay.BudoLocalPlayer{f.s.RoleID: {ID: f.s.RoleID, Account: f.s.Account, Branch: 1, Score: 30}, 9919: {ID: 9919, Account: "other", Branch: 1, Score: 10}, 9920: {ID: 9920, Account: "other-branch", Branch: 2, Score: 100}}})
		if err != nil {
			return err
		}
		r.Data = map[string]json.RawMessage{gameplay.BudoLocalKey: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seq := int64(0)
	call := func(op, key string) message.Result {
		seq++
		out, err := reg.Dispatch(f.s, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: map[string]any{"activityId": int64(864), key: int64(801)}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := call("rankState", "rankType"); out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	if out := call("getRankReward", "rankTid"); out.Response.Code == nil {
		t.Fatal("early rank reward")
	}
	f.now = time.Unix(begin+6*86400+1, 0)
	before := gameplay.Get(f.load(), gameplay.Key(13005, 101000))
	if out := call("getRankReward", "rankTid"); out.Response.Code != nil {
		t.Fatal(out.Response.Code)
	}
	after := gameplay.Get(f.load(), gameplay.Key(13005, 101000))
	if after <= before {
		t.Fatal("rank reward not persisted")
	}
	if out := call("getRankReward", "rankTid"); out.Response.Code == nil || gameplay.Get(f.load(), gameplay.Key(13005, 101000)) != after {
		t.Fatal("duplicate rank reward")
	}
	if out := call("rankState", "rankType"); out.Response.Code != nil {
		t.Fatal("query after refusal", out.Response.Code)
	}
}
