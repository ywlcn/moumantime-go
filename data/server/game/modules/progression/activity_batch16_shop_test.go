package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

// Covers the native request, durable purchase receipt and dedicated detail push.
// Calling only the gameplay shop would miss the former generic-detail refusal.
func TestBatch16JoyShopPurchaseRefreshAndReplay(t *testing.T) {
	ctx, reg, session, _ := productionWriteSetup(t)
	ctx.Engine.Now = func() time.Time { return time.Date(2026, 10, 26, 4, 0, 0, 0, time.UTC) }
	_, err := ctx.Store.Transaction(session.Account, func() *storage.Role { return ctx.Initialize(session.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 5150), 1)
		r.Set(gameplay.Key(2004, 975), 1)
		r.Set(gameplay.Key(2004, 8022), 1)
		r.Set(1061, 1)
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{809, 814, 816, 817, 818} {
		request := proto.Request{Sequence: int64(100 + i*10), Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": id, "mallId": int64(40001), "count": int64(1)}}
		out, er := reg.Dispatch(session, request)
		if er != nil || out.Response.Code != nil {
			t.Fatalf("buy %d: %v %+v", id, er, out.Response)
		}
		found := false
		for _, push := range out.Pushes {
			if push.OpCode != 1002 {
				continue
			}
			for _, raw := range push.Data.(map[string]any)["activityDataList"].([]any) {
				d := raw.(map[string]any)
				actualID, _ := message.Integer(d["activityId"])
				if actualID != id {
					continue
				}
				for _, row := range d["mallBuyCountList"].([]any) {
					v := row.(map[string]any)
					if v["mallId"] == int64(40001) && v["count"] == int64(1) {
						found = true
					}
				}
			}
		}
		if !found {
			t.Fatalf("purchase %d did not refresh native mall count", id)
		}
		if replay, er := reg.Dispatch(session, request); er != nil || replay.Response.Code != nil {
			t.Fatalf("replay %d: %v %+v", id, er, replay.Response)
		}
		request.Sequence++
		request.Data.(map[string]any)["count"] = int64(2)
		if remaining, er := reg.Dispatch(session, request); er != nil || remaining.Response.Code != nil {
			t.Fatalf("remaining limit %d: %v %+v", id, er, remaining.Response)
		}
		request.Sequence++
		request.Data.(map[string]any)["count"] = int64(1)
		if denied, er := reg.Dispatch(session, request); er != nil || denied.Response.Code == nil {
			t.Fatalf("over-limit %d: %v %+v", id, er, denied.Response)
		}
	}
	r, err := ctx.Store.Transaction(session.Account, func() *storage.Role { return ctx.Initialize(session.Account) }, func(*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got := gameplay.Get(r, gameplay.Key(13005, 101000)); got != 850 {
		t.Fatalf("replay/limit changed jade: got %d want 850", got)
	}
}

func TestBatch16RocketShopRejectsNonPioneerWithoutDisconnect(t *testing.T) {
	ctx, reg, session, _ := productionWriteSetup(t)
	ctx.Engine.Now = func() time.Time { return time.Date(2026, 10, 22, 2, 0, 0, 0, time.UTC) }
	_, err := ctx.Store.Transaction(session.Account, func() *storage.Role { return ctx.Initialize(session.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8034), 1)
		r.Set(1061, 1)
		r.Set(gameplay.Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	request := proto.Request{Sequence: 100, Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": int64(841), "mallId": int64(40001), "count": int64(1)}}
	out, err := reg.Dispatch(session, request)
	if err != nil || out.Response.Code == nil {
		t.Fatalf("non-pioneer: %v %+v", err, out.Response)
	}
	r, err := ctx.Store.LoadOrCreate(session.Account, func() *storage.Role { return ctx.Initialize(session.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 101000)) != 1000 {
		t.Fatal("refused purchase debited jade")
	}
	out, err = reg.Dispatch(session, proto.Request{Sequence: 101, Module: "activity", Operation: "detail", Data: map[string]any{"activityId": int64(841)}})
	if err != nil || out.Response.Code != nil {
		t.Fatalf("request after refusal: %v %+v", err, out.Response)
	}
}
