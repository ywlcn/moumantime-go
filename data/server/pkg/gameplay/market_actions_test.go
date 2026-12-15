package gameplay

import (
	"encoding/json"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMarketOneKeyInventoryAndCustomer(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1792580000, 0) }}
	r := &storage.Role{ID: 123456, Attributes: map[string]any{}}
	r.Set(Key(2004, 990), 1)
	r.Set(17074, 1)
	r.Set(13074, -1)
	r.Set(Key(5074, 100001), 1)
	r.Set(Key(5074, 100004), 1)
	unit := (e.marketLevel(100001, 1).N("piece_count")*1050 + 999) / 1000
	r.Set(Key(13005, 100001), unit*3+1)
	r.Set(Key(13005, 100004), 99999999)
	if err = e.MarketCustomer(r, 102046); err == nil {
		t.Fatal("unowned giant accepted")
	}
	r.Set(Key(1022, 102046), 1)
	if err = e.MarketCustomer(r, 102046); err != nil {
		t.Fatal(err)
	}
	if err = e.MarketCustomer(r, 102046); err != nil {
		t.Fatal(err)
	}
	if err = e.MarketOneKey(r, map[int64]bool{100001: false, 100004: true}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100001)) != 1 || Get(r, Key(13005, 100004)) != 99999999 {
		t.Fatal("wrong selection or stock debit")
	}
	var total int64
	for slot := int64(1); slot <= 20; slot++ {
		total += Get(r, Key(2074, 100001*100+slot))
	}
	if total != 3 {
		t.Fatalf("stocked %d, want 3", total)
	}
	if state(r)["market:price:10000101"] != unit*cfg.Get("Market", 100001).N("price")*1005/1000000 {
		t.Fatal("customer price bonus missing or repeated")
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	r = &restored
	if err = e.MarketOneKey(r, map[int64]bool{100001: false, 100004: true}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100001)) != 1 {
		t.Fatal("replay overdrew inventory")
	}
	// A warehouse upgrade changes the piece size and the listed price. One-key
	// must sell the leftover at the old price and keep filling, not refuse.
	r.Set(8074, 2)
	r.Set(Key(13005, 100001), 10000000)
	beforeMoney := Get(r, Key(4074, 100001))
	if err = e.MarketOneKey(r, map[int64]bool{100001: false, 100004: true}, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(4074, 100001)) <= beforeMoney || Get(r, Key(2074, 10000101)) <= 0 {
		t.Fatal("repriced stall was not restocked", Get(r, Key(4074, 100001)), Get(r, Key(2074, 10000101)))
	}
	// Production uses a transaction copy: an invalid selection cannot change
	// valid-stall stock or preferences even when it follows a valid key.
	before, _ := json.Marshal(r)
	var working storage.Role
	_ = json.Unmarshal(before, &working)
	if err = e.MarketOneKey(&working, map[int64]bool{100001: false, 999999: false}, false); err == nil {
		t.Fatal("unknown stall accepted")
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed selection leaked state")
	}
}
