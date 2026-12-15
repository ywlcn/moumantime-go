package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTongBaoActivityAtomicPurchase(t *testing.T) {
	e := teamPveTestEngine(t)
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	r.Set(Key(2004, 5019), 1)
	if err := e.Grant(r, NewAward(), 101035, 200); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
	snapshot := func() string { b, _ := json.Marshal(r); return string(b) }
	refuse := func(mall int64, seq int64) {
		t.Helper()
		before := snapshot()
		_, err := e.TongBaoRecharge(r, 802, mall, nonce, seq)
		if !IsRefusal(err) || snapshot() != before {
			t.Fatalf("non-atomic refusal %d: %v", mall, err)
		}
	}
	refuse(140003432, 1) // A choice must precede payment.
	for i, id := range []int64{140003432, 140003433, 140003434} {
		selections := []any{map[string]any{"index": int64(1), "selectIndex": int64(0)}}
		if i == 2 {
			selections = append(selections, map[string]any{"index": int64(2), "selectIndex": int64(0)})
		}
		_, err := e.GenericActivityCommand(r, 802, "optionalGiftSelect", map[string]any{"mallSelectItemsMsg": map[string]any{"mallId": id, "selectItem": selections}})
		if err != nil {
			t.Fatal(err)
		}
		before := snapshot()
		_, err = e.GenericActivityCommand(r, 802, "buyMall", map[string]any{"mallId": id, "count": int64(1)})
		if !IsRefusal(err) || snapshot() != before {
			t.Fatal("paid product bypass", err)
		}
		seq := int64(i + 1)
		if _, err = e.TongBaoRecharge(r, 802, id, nonce, seq); err != nil {
			t.Fatal(err)
		}
		before = snapshot()
		if _, err = e.TongBaoRecharge(r, 802, id, nonce, seq); err != nil || snapshot() != before {
			t.Fatal("duplicate changed state", err)
		}
		refuse(id, seq+1)
	}
	if Get(r, Key(13005, 101035)) != 84 || Get(r, 1015) != 116 || Get(r, Key(13005, 133081)) != 21 {
		t.Fatal("wrong fulfilment", r.Attributes)
	}
	var loaded storage.Role
	if err := json.Unmarshal([]byte(snapshot()), &loaded); err != nil {
		t.Fatal(err)
	}
	r = &loaded
	refuse(140003432, 4)
	refuse(1, 4)
	now = now.Add(6 * 24 * time.Hour)
	refuse(140003432, 4)
}
