package gameplay

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestWithYouExistingDailyFreeGift(t *testing.T) {
	e, _, actor, _ := withYouFixture(t)
	beforeItem := Get(actor, Key(13005, 137002))
	beforeDiamond := Get(actor, Key(13005, 101000))
	detail, err := e.GenericActivityDetail(actor, WithYouActivityID)
	if err != nil {
		t.Fatal(err)
	}
	buy := func() error {
		_, err := e.GenericActivityCommand(actor, WithYouActivityID, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)})
		return err
	}
	if err = buy(); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 137002)) != beforeItem+10 || Get(actor, Key(13005, 101000)) != beforeDiamond {
		t.Fatal("free offer changed cost or reward")
	}
	after, err := e.GenericActivityDetail(actor, WithYouActivityID)
	if err != nil {
		t.Fatal(err)
	}
	if err = buy(); !IsRefusal(err) {
		t.Fatal("daily free offer must reject repeat", err)
	}
	if Get(actor, Key(13005, 137002)) != beforeItem+10 {
		t.Fatal("repeat granted items")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC) }
	if err = buy(); err != nil || Get(actor, Key(13005, 137002)) != beforeItem+20 {
		t.Fatal("next-day existing free entitlement", err)
	}
	if output := os.Getenv("WITHYOU_FREE_GIFT_WIRE_OUT"); output != "" {
		raw, err := json.Marshal(map[string]any{"before": detail, "after": after})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
