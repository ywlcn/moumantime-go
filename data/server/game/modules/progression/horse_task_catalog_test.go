package progression

import (
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestHorseTaskCatalogRoutesAndReceipts(t *testing.T) {
	f := newAstrologyFixture(t)
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}
	m.registerActivities(reg)
	id := int64(0)
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8008), 1)
		r.Set(gameplay.Key(13005, 101000), 2000)
		if err := f.e.HorseActivityDaily(r); err != nil {
			return err
		}
		id = gameplay.Get(r, 4302)
		r.State["horse:activity-score"] = 100
		return nil
	})
	seq := int64(200)
	call := func(op string, args map[string]any) message.Result {
		t.Helper()
		seq++
		args["activityId"] = id
		res, err := reg.Dispatch(f.s, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: args})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, test := range []struct {
		op   string
		args map[string]any
	}{{"getConditionRewards", map[string]any{"idList": []any{int64(35101)}}}, {"buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}}, {"getBattlePassRewards", map[string]any{"idList": []any{int64(35201)}}}, {"getFundsAward", map[string]any{}}} {
		res := call(test.op, test.args)
		if res.Response.Code != nil {
			t.Fatal(test.op, res.Response.Code)
		}
		if len(res.Pushes) == 0 {
			t.Fatal(test.op, "no condition/detail refresh")
		}
		if test.op != "getConditionRewards" {
			balance := gameplay.Get(f.load(), gameplay.Key(13005, 101000))
			replay, err := reg.Dispatch(f.s, proto.Request{Sequence: seq, Module: "activity", Operation: test.op, Data: test.args})
			if err != nil || replay.Response.Code != nil || gameplay.Get(f.load(), gameplay.Key(13005, 101000)) != balance {
				t.Fatal(test.op, "same-sequence replay changed assets or failed", err, replay.Response.Code)
			}
		}
	}
	before := gameplay.Get(f.load(), gameplay.Key(13005, 101000))
	res := call("buyMall", map[string]any{"mallId": int64(1), "count": int64(1)})
	if res.Response.Code == nil || gameplay.Get(f.load(), gameplay.Key(13005, 101000)) != before {
		t.Fatal("duplicate purchase changed assets")
	}
	res = call("getFundsAward", map[string]any{})
	if res.Response.Code == nil {
		t.Fatal("fund duplicate")
	}
	res = call("detail", map[string]any{})
	if res.Response.Code != nil {
		t.Fatal("detail after refusal")
	}
}
