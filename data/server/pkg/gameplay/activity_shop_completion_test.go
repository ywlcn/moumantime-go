package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestCompletionShopsPurchaseReceiptLimitAndRestart(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, section := range activityShopCompletion {
		if section.ActivityID == 841 {
			continue
		} // Authoritative pioneer transaction has its own regression.
		for _, row := range section.Offers {
			t.Run(fmt.Sprintf("%d-%d", section.ActivityID, row.ID), func(t *testing.T) {
				id := section.ActivityID
				if id == 813 {
					now = time.Date(2026, 10, 21, 2, 0, 0, 0, time.UTC)
				} else {
					now = time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
				}
				account := fmt.Sprintf("completion-%d-%d", id, row.ID)
				if cfg.Get("Item", row.CostItem) == nil {
					t.Fatal("unknown cost")
				}
				for _, prize := range row.Rewards {
					if cfg.Get("Item", prize.Item) == nil {
						t.Fatal("unknown reward", prize.Item)
					}
				}
				maker := func() *storage.Role {
					r := &storage.Role{ID: row.ID, Account: account, Attributes: map[string]any{}}
					r.Set(1061, 1)
					r.Set(Key(2004, 5150), true)
					r.Set(Key(2004, 975), true)
					r.Set(Key(2004, 8022), true)
					if id != 814 && id != 816 && id != 817 && id != 809 && id != 818 {
						d := activityDefinitionByID(id)
						r.Set(Key(2004, d.Unlock), true)
					}
					r.Set(Key(13005, row.CostItem), row.Cost*1000)
					return r
				}
				buy := func(r *storage.Role, n int64) (any, error) {
					return e.GenericActivityCommand(r, id, "buyMall", map[string]any{"activityId": id, "mallId": row.ID, "count": n})
				}
				nonce := fmt.Sprintf("%016x%032x", now.Unix(), row.ID)
				transaction := func(seq int64, n int64) error {
					_, er := store.Transaction(account, maker, func(r *storage.Role) error {
						_, er := e.LimitedReceipt(r, nonce, seq, "activity.buyMall", []any{id, row.ID, n}, func(c *storage.Role) (any, error) { return buy(c, n) })
						return er
					})
					return er
				}
				if err := transaction(1, 1); err != nil {
					t.Fatal(err)
				}
				if err := transaction(1, 1); err != nil {
					t.Fatal("replay", err)
				}
				r, err := store.LoadOrCreate(account, maker)
				if err != nil {
					t.Fatal(err)
				}
				if Get(r, Key(13005, row.CostItem)) != row.Cost*999 {
					t.Fatal("double debit")
				}
				for _, prize := range row.Rewards {
					if Get(r, Key(13005, prize.Item)) != prize.Count {
						t.Fatal("award", prize)
					}
				}
				// Serialize/reopen the exact persisted progress before checking its cap.
				blob, _ := json.Marshal(r)
				var reopened storage.Role
				if err = json.Unmarshal(blob, &reopened); err != nil {
					t.Fatal(err)
				}
				if _, err := buy(&reopened, row.Limit); !IsRefusal(err) {
					t.Fatal("limit after reopen", err)
				}
				if err := transaction(2, row.Limit-1); err != nil {
					t.Fatal(err)
				}
				if err := transaction(3, 1); !IsRefusal(err) {
					t.Fatal("overbuy", err)
				}
				old := now
				now = now.Add(24 * time.Hour)
				err = transaction(4, 1)
				if row.Daily && err != nil {
					t.Fatal("daily reset", err)
				}
				if !row.Daily && !IsRefusal(err) {
					t.Fatal("period cap reset early", err)
				}
				now = old
			})
		}
	}
}

func TestCompletionShopsNativeWire(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	r := &storage.Role{ID: 40000, Account: "completion-wire", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 5150), true)
	all := []any{}
	r.Set(Key(2004, 975), true)
	r.Set(Key(2004, 8022), true)
	for _, id := range []int64{809, 813, 814, 816, 817, 818, 841, 847, 865, 867} {
		if id != 814 && id != 816 && id != 817 && id != 809 && id != 818 {
			r.Set(Key(2004, activityDefinitionByID(id).Unlock), true)
		}
		var out any
		if id == 867 {
			out, err = e.TeamWestLandLocalDetail(r)
		} else {
			out, err = e.ActivityDetail(r, id)
		}
		if err != nil {
			t.Fatal(id, err)
		}
		all = append(all, out)
	}
	if dest := os.Getenv("COMPLETION_SHOPS_WIRE"); dest != "" {
		b, _ := json.MarshalIndent(all, "", "  ")
		if err = os.WriteFile(dest, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
