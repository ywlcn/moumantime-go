package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func songMarketRole(t *testing.T, e *Engine, account string) *storage.Role {
	t.Helper()
	r := songTestRole(t, e, time.Now().UnixNano()%1000000000+1000, account)
	r.Set(Key(2004, 5908), 1)
	return r
}

func TestSongTradeActualPricesInventoryWeightedCostAndSettlement(t *testing.T) {
	e := ployTestEngine(t)
	r := songMarketRole(t, e, "song-trade")
	money := Get(r, Key(13005, 154002))
	out, err := e.SongTrade(r, false, []int64{66}, []int64{10})
	if err != nil {
		t.Fatal(err)
	}
	award := out.(*Award)
	if len(award.IDs) != 1 || award.IDs[0] != Key(13005, 154034) || award.Counts[0] != 10 || Get(r, Key(13005, 154002)) != money-5760 || Get(r, 11164) != 150 || Get(r, Key(17164, 66)) != 10 || Get(r, Key(31164, 154034)) != 5760 {
		t.Fatal("actual buy cost, quota, weight or native award differs")
	}
	out, err = e.SongTrade(r, true, []int64{19}, []int64{4})
	if err != nil {
		t.Fatal(err)
	}
	sale := out.(*SongSale)
	if sale.Bargain || sale.TotalPrice != 2304 || sale.BaseCost != 2304 || sale.AwardData.IDs[0] != Key(13005, 154002) || sale.AwardData.Counts[0] != 2304 || Get(r, 11164) != 90 {
		t.Fatal("same-city sell must use current buy price without bargain", sale)
	}
	r.Set(1164, e.Config.Constants.N("SONG_GOODS_PRICE_CHANGE_DURATION")) // Isolated travel-clock fixture, no move route is claimed.
	if _, err := e.SongTrade(r, false, []int64{66}, []int64{2}); err != nil {
		t.Fatal(err)
	}
	if Get(r, 42164) != 1 || Get(r, Key(31164, 154034)) != 4596 || Get(r, Key(30164, 154034)) != 8 {
		t.Fatal("actual original round-one price or weighted acquisition failed")
	}
	out, err = e.SongTrade(r, true, []int64{19}, []int64{3})
	if err != nil {
		t.Fatal(err)
	}
	sale = out.(*SongSale)
	if sale.TotalPrice != 1710 || sale.BaseCost != 1723 || Get(r, Key(31164, 154034)) != 2873 || Get(r, Key(30164, 154034)) != 5 {
		t.Fatal("partial sale must consume proportional held cost and preserve remainder", sale)
	}
	r.Set(2164, 21) // Arrival fixture only; this batch does not implement travel.
	out, err = e.SongTrade(r, true, []int64{21}, []int64{5})
	if err != nil {
		t.Fatal(err)
	}
	sale = out.(*SongSale)
	// round one sell change -17 per mille: 643+floor(67*-17/1000)=641;
	// successful bargain adds 50/2 per mille: 643+floor(67*8/1000)=643.
	want := int64(3205)
	if sale.Bargain {
		want = 3215
	}
	if sale.TotalPrice != want || sale.BaseCost != 2873 || Get(r, Key(13005, 154034)) != 0 || Get(r, Key(31164, 154034)) != 0 || Get(r, 11164) != 0 {
		t.Fatal("imported cargo sale or final cost clearing differs", sale)
	}
	if Get(r, 37164) != 12 || Get(r, 38164) != 12 || Get(r, 39164) != 2304+1710+want {
		t.Fatal("trade history counters did not consume actual buys/sales")
	}
}

func TestSongTradeRefusalLimitsNoPartialMutationAndSupply(t *testing.T) {
	e := ployTestEngine(t)
	r := songMarketRole(t, e, "song-trade-refusal")
	deny := func(sell bool, goods, counts []int64) {
		t.Helper()
		before, _ := json.Marshal(r)
		if _, err := e.SongTrade(r, sell, goods, counts); !IsRefusal(err) {
			t.Fatal("expected business refusal", err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("refused batch leaked quota/assets/state")
		}
	}
	deny(false, []int64{66, 66}, []int64{1, 1})
	deny(false, []int64{66, 1}, []int64{1, 1})  // First valid line must roll back on second foreign city.
	deny(false, []int64{66, 67}, []int64{1, 1}) // Reputation-locked second item.
	deny(false, []int64{66}, []int64{34})       // 510 actual weight exceeds original 500 capacity.
	deny(false, []int64{66}, []int64{1000001})
	deny(true, []int64{19}, []int64{1})
	r.Set(Key(17164, 66), 300)
	deny(false, []int64{66}, []int64{1})
	r.Set(1164, e.Config.Constants.N("SONG_SUPPLY_GOODS_DURATION"))
	if _, err := e.SongTrade(r, false, []int64{66}, []int64{1}); err != nil {
		t.Fatal("actual supply round did not reset quota", err)
	}
	if Get(r, 41164) != 1 || Get(r, Key(17164, 66)) != 1 || Get(r, 42164) != 4 {
		t.Fatal("supply/price round mismatch")
	}
	r.Set(6164, 21)
	deny(false, []int64{66}, []int64{1})
	r.Set(6164, 0)
	r.Set(Key(13005, 154002), 0)
	deny(false, []int64{66}, []int64{1})
	r.Set(Key(31164, 154034), songSafeMax)
	r.Set(2164, 21)
	deny(true, []int64{21}, []int64{1}) // Cannot sell below the native minimum weighted-cost ratio.
	r.Set(Key(13005, 154002), songSafeMax)
	r.Set(2164, 19)
	deny(true, []int64{19}, []int64{1}) // Money overflow after cargo debit must roll back.
	unknown := int64(999999)
	e.Config.Index["Item"][unknown] = gameconfig.Row{"tid": unknown, "type": int64(53)}
	if err := e.Grant(r, NewAward(), unknown, 1); !IsRefusal(err) {
		t.Fatal("unknown type53 cargo was granted", err)
	}
	if err := e.Grant(r, NewAward(), 154034, songSafeMax); !IsRefusal(err) {
		t.Fatal("existing cargo overflow was granted", err)
	}
}

func TestSongTradeConcurrentSingleAffordableBuyAndSingleOwnedSaleRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("song-trade-race-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songMarketRole(t, e, account)
		r.Set(Key(13005, 154002), 576)
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	race := func(sell bool, id int64) {
		t.Helper()
		results := make(chan error, 8)
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				store := a
				if i%2 == 1 {
					store = b
				}
				_, err := store.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTrade(r, sell, []int64{id}, []int64{1}); return err })
				results <- err
			}(i)
		}
		wg.Wait()
		close(results)
		success := 0
		for err := range results {
			if err == nil {
				success++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if success != 1 {
			t.Fatal("concurrent inventory/currency invariant violated", sell, success)
		}
	}
	race(false, 66)
	before, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(before)
	injected := errors.New("injected trade failure after sale")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTrade(r, true, []int64{19}, []int64{1}); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	after, err := reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := json.Marshal(after)
	if string(snapshot) != string(actual) {
		t.Fatal("failed transaction leaked sold cargo or income")
	}
	race(true, 19)
	final, err := reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(final, Key(13005, 154002)) != 576 || Get(final, Key(13005, 154034)) != 0 || Get(final, Key(17164, 66)) != 1 || Get(final, 38164) != 1 {
		t.Fatal("committed buy/sell not preserved on reopen")
	}
}
