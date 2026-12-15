package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestPrivilegeCardPurchaseNativeProductsAndPersistence(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
	r.Set(Key(2004, 1006), 1)
	r.Set(Key(2004, 8024), 1)
	r.Set(Key(13005, 101035), 1000)
	nonce := fmt.Sprintf("%016x%s", now, "12345678901234567890123456789012")
	seq := int64(0)
	for _, mall := range []int64{120000000, 120000001, 120000009, 120000010, 120000011, 120000012, 120000013} {
		seq++
		if _, err := e.TongBaoRecharge(r, 0, mall, nonce, seq); err != nil {
			t.Fatal(mall, err)
		}
		before, _ := json.Marshal(r)
		if _, err := e.TongBaoRecharge(r, 0, mall, nonce, seq); err != nil {
			t.Fatal("same request replay", err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("purchase duplicated", mall)
		}
	}
	if Get(r, Key(13005, 101035)) != 694 || Get(r, Key(13005, 101000)) != 7680 || Get(r, 1015) != 306 {
		t.Fatal("configured costs/immediate rewards/recharge credit differ")
	}
	if Get(r, 1025) != now+30*86400 || Get(r, 28063) != 1 || Get(r, 4025) != 1 || Get(r, 29063) != 1 {
		t.Fatal("entitlements not activated")
	}
	for _, kind := range []int64{7, 8, 9, 10} {
		if (Get(r, Key(9025, kind))+28800)/86400 != (now+28800)/86400+14 {
			t.Fatal("super and individual week entitlement did not stack", kind)
		}
	}
	// Durable serialized entitlements are enough to claim; no UI-only activation.
	data, _ := json.Marshal(r)
	var restored storage.Role
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int64{1, 2, 7, 8, 9, 10} {
		if _, err := e.ClaimPrivilegeCard(&restored, kind); err != nil {
			t.Fatal("claim after reopen", kind, err)
		}
		if _, err := e.ClaimPrivilegeCard(&restored, kind); !IsRefusal(err) {
			t.Fatal("duplicate daily claim", kind, err)
		}
	}
	e.Now = func() time.Time { return time.Unix(now+31*86400, 0) }
	if err := e.RechargeSync(&restored); err != nil {
		t.Fatal(err)
	}
	if Get(&restored, 28063) != 0 || Get(&restored, 29063) != 1 {
		t.Fatal("month expiry/lifetime flags")
	}
	if _, err := e.ClaimPrivilegeCard(&restored, 1); !IsRefusal(err) {
		t.Fatal("expired month claim", err)
	}
	if _, err := e.ClaimPrivilegeCard(&restored, 7); !IsRefusal(err) {
		t.Fatal("expired week claim", err)
	}
	if _, err := e.ClaimPrivilegeCard(&restored, 2); err != nil {
		t.Fatal("lifetime next-day claim", err)
	}
}

func TestPrivilegeCardPurchaseLimitsAndRollback(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Sec()
	nonce := fmt.Sprintf("%016x%s", now, "12345678901234567890123456789012")
	newRole := func() *storage.Role {
		r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
		r.Set(Key(2004, 1006), 1)
		r.Set(Key(2004, 8024), 1)
		r.Set(Key(13005, 101035), 1000)
		return r
	}
	for _, tc := range []struct {
		name  string
		mall  int64
		setup func(*storage.Role)
	}{
		{"locked", 120000000, func(r *storage.Role) { r.Set(Key(2004, 1006), 0) }},
		{"week locked", 120000009, func(r *storage.Role) { r.Set(Key(2004, 8024), 0) }},
		{"insufficient", 120000001, func(r *storage.Role) { r.Set(Key(13005, 101035), 1) }},
		{"lifetime duplicate", 120000001, func(r *storage.Role) { r.Set(4025, 1) }},
		{"month cap", 120000000, func(r *storage.Role) { r.Set(1025, now+151*86400) }},
		{"super cap one component", 120000009, func(r *storage.Role) { r.Set(Key(9025, 8), now+84*86400) }},
		{"reward overflow", 120000000, func(r *storage.Role) { r.Set(Key(13005, 101000), int64(9007199254740991)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRole()
			tc.setup(r)
			before, _ := json.Marshal(r)
			if _, err := e.TongBaoRecharge(r, 0, tc.mall, nonce, 1); !IsRefusal(err) {
				t.Fatal("expected refusal", err)
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				t.Fatal("refusal changed assets or entitlements")
			}
		})
	}
	// Exact renewal maximum remains valid; no early rounding of month duration.
	r := newRole()
	r.Set(1025, now+150*86400)
	if _, err := e.TongBaoRecharge(r, 0, 120000000, nonce, 1); err != nil || Get(r, 1025) != now+180*86400 {
		t.Fatal("month renewal boundary", err)
	}
}

func TestPrivilegeCardCatalogCivilizationEntitlements(t *testing.T) {
	e := teamPveTestEngine(t)
	if privilegeProductsErr != nil || len(privilegeProducts) != 10 {
		t.Fatal("invalid catalog", privilegeProductsErr)
	}
	for _, mall := range []int64{120000006, 120000007, 120000008} {
		r := &storage.Role{ID: 10001, Attributes: map[string]any{}}
		product := privilegeProducts[mall]
		for _, unlock := range product.Unlock {
			r.Set(Key(2004, unlock), 1)
		}
		r.Set(Key(13005, 101035), 100)
		nonce := fmt.Sprintf("%016x%s", e.Sec(), "12345678901234567890123456789012")
		if _, err := e.TongBaoRecharge(r, 0, mall, nonce, 1); err != nil {
			t.Fatal(mall, err)
		}
		if Get(r, product.ExpiryAttributes[0]) != 1 || Get(r, Key(13005, 101035)) != 88 {
			t.Fatal("civilization entitlement/cost", mall)
		}
		before, _ := json.Marshal(r)
		if _, err := e.TongBaoRecharge(r, 0, mall, nonce, 2); !IsRefusal(err) {
			t.Fatal("duplicate civilization", err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("duplicate changed state")
		}
	}
}
