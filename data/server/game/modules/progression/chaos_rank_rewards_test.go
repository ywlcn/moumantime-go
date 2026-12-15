package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestBatch17ChaosRankRegistry(t *testing.T) {
	ctx, reg, s, _ := productionWriteSetup(t)
	ctx.Engine.Now = func() time.Time { return time.Date(2026, 10, 22, 2, 0, 0, 0, time.UTC) }
	_, err := ctx.Store.Transaction(s.Account, func() *storage.Role { return ctx.Initialize(s.Account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8022), true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, tid := range []int64{2210, 2211, 2212} {
		out, er := reg.Dispatch(s, proto.Request{Sequence: tid, Module: "activity", Operation: "rankState", Data: map[string]any{"activityId": int64(818), "rankType": tid}})
		if er != nil || out.Response.Code != nil {
			t.Fatal("state", tid, er, out.Response)
		}
		v := out.Response.Data.(map[string]any)
		if v["myRank"] != int64(0) || v["reward"] != false {
			t.Fatal("empty state", v)
		}
		for _, op := range []string{"getRankReward", "getCommonRankReward"} {
			field := "rankType"
			if op == "getRankReward" {
				field = "rankTid"
			}
			out, er = reg.Dispatch(s, proto.Request{Sequence: tid + 100, Module: "activity", Operation: op, Data: map[string]any{"activityId": int64(818), field: tid}})
			if er != nil || out.Response.Code == nil {
				t.Fatal("premature reward", er, out.Response)
			}
		}
	}
	out, er := reg.Dispatch(s, proto.Request{Sequence: 5000, Module: "activity", Operation: "detail", Data: map[string]any{"activityId": int64(818)}})
	if er != nil || out.Response.Code != nil {
		t.Fatal("refusal broke detail", er, out.Response)
	}
}
