package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestBatch16ChaosFundRegistryPurchaseAndClaim(t *testing.T) {
	ctx, reg, s, _ := productionWriteSetup(t)
	ctx.Engine.Now = func() time.Time { return time.Date(2026, 10, 22, 2, 0, 0, 0, time.UTC) }
	_, err := ctx.Store.Transaction(s.Account, func() *storage.Role { return ctx.Initialize(s.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8022), true)
		r.Set(1061, 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		if er := ctx.Engine.Sync(r); er != nil {
			return er
		}
		r.Set(gameplay.Key(13005, 101000), 10000)
		r.Set(gameplay.Key(13005, 176052), 100)
		if _, er := ctx.Engine.ChaosJourneyExplore(r, "enter", 818, 0, 0, 0); er != nil {
			return er
		}
		if _, er := ctx.Engine.ChaosJourneyExplore(r, "explore", 818, 1, 0, 0); er != nil {
			return er
		}
		_, er := ctx.Engine.ChaosJourneyExplore(r, "executeEvent", 818, 0, 0, 1)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	claim := proto.Request{Sequence: 100, Module: "activity", Operation: "getBattlePassRewards", Data: map[string]any{"activityId": int64(818), "idList": []any{int64(58001)}}}
	if out, er := reg.Dispatch(s, claim); er != nil || out.Response.Code != nil {
		t.Fatal("free", er, out.Response)
	}
	for i, mid := range []int64{41001, 41002} {
		q := proto.Request{Sequence: int64(101 + i), Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": int64(818), "mallId": mid, "count": int64(1)}}
		for j := 0; j < 2; j++ {
			out, er := reg.Dispatch(s, q)
			if er != nil || out.Response.Code != nil {
				t.Fatal("purchase/replay", mid, er, out.Response)
			}
			if len(out.Pushes) == 0 {
				t.Fatal("missing world detail")
			}
		}
	}
	claim.Sequence = 104
	if out, er := reg.Dispatch(s, claim); er != nil || out.Response.Code != nil {
		t.Fatal("paid", er, out.Response)
	}
	before, err := ctx.Store.LoadOrCreate(s.Account, func() *storage.Role { return ctx.Initialize(s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	jade := gameplay.Get(before, gameplay.Key(13005, 101000))
	claim.Sequence = 105
	out, err := reg.Dispatch(s, claim)
	if err != nil || out.Response.Code == nil {
		t.Fatal("duplicate claimed", err, out.Response)
	}
	after, err := ctx.Store.LoadOrCreate(s.Account, func() *storage.Role { return ctx.Initialize(s.Account) })
	if err != nil || gameplay.Get(after, gameplay.Key(13005, 101000)) != jade {
		t.Fatal("persisted replay reward", err)
	}
	if _, err = ctx.Engine.ChaosFundClaim(after, 818, []int64{58001}, true); !gameplay.IsRefusal(err) {
		t.Fatal("reloaded ledger", err)
	}
}
