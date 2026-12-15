package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestActivityHelpReadDoesNotReinitializeClient(t *testing.T) {
	ctx, reg, session, _ := productionWriteSetup(t)
	_, err := ctx.Store.Transaction(session.Account, func() *storage.Role { return ctx.Initialize(session.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5019), 1)
		r.Set(1052, 8)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"getUnionRechargeNameList", "getUnionRechargeRewardNameList"} {
		obj := map[string]any{"activityId": int64(802)}
		if op == "getUnionRechargeRewardNameList" {
			obj["conditionId"] = int64(2)
		}
		for i := 0; i < 2; i++ {
			out, err := reg.Dispatch(session, proto.Request{Sequence: int64(i + 1), Module: "activity", Operation: op, Data: obj})
			if err != nil || out.Response.Code != nil {
				t.Fatalf("%s: %v %+v", op, err, out.Response)
			}
			for _, p := range out.Pushes {
				if p.OpCode == 1002 {
					t.Fatal("read-only help query reinitializes native activity")
				}
			}
		}
	}
}
