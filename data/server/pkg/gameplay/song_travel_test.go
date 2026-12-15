package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func songTravelRole(t *testing.T, e *Engine, account string) *storage.Role {
	r := songMarketRole(t, e, account)
	if _, err := e.SongDevelopment(r, "invest", map[string]any{"tid": int64(19), "value": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SongTrade(r, false, []int64{66}, []int64{10}); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestSongTravelPathClockSpeedCostDurabilityAndDelayedArrival(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "song-travel-clock")
	if err := e.Grant(r, NewAward(), 154000, 1000); err != nil {
		t.Fatal(err)
	}
	money := Get(r, Key(13005, 154002))
	if _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	duration := Get(r, 4164)
	if duration != 25200 || Get(r, 26164) != 300 || Get(r, 12164) != 150 || Get(r, 13164) != 0 || Get(r, 2164) != 19 || Get(r, 6164) != 21 || Get(r, Key(13005, 154000)) != 1000 {
		t.Fatal("native road duration/durability or no-energy departure differs", duration)
	}
	before, _ := json.Marshal(r)
	if _, err := e.SongTravel(r, "arriveCity", nil, 0); !IsRefusal(err) {
		t.Fatal("premature arrival accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("early arrival mutated state")
	}
	now += 10
	if _, err := e.SongTravel(r, "speedUp", nil, 50); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3164) != 1900000000-50 || Get(r, Key(13005, 154000)) != 950 || Get(r, 44164) != 50 || Get(r, Key(6005, 154000)) != 50 {
		t.Fatal("speed-up did not consume real energy or shift journey time")
	}
	if _, err := e.SongDevelopment(r, "upgradeTitle", nil); !IsRefusal(err) {
		t.Fatal("travel allowed a rate-changing development", err)
	}
	now += duration * 10 // Long offline time must settle only the one saved journey.
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 2164) != 19 || Get(r, 6164) != 21 || Get(r, 1164) != 0 {
		t.Fatal("login skipped the original explicit arrival consumer")
	}
	out, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	arrival := out.(*SongArrival)
	rate := e.songRow("SongCityInvest", "type", e.Config.Get("SongCity", 19).N("type"), 1).N("dividend_value")
	want := rate * (duration / 3600)
	if len(arrival.CityDividendList) != 1 || arrival.CityDividendList[0].City != 19 || arrival.CityDividendList[0].Money != want || len(arrival.PetExpList) != 0 || len(arrival.AwardData.Counts) < 1 || arrival.AwardData.Counts[0] != want || Get(r, Key(13005, 154002)) != money+want {
		t.Fatal("saved investment dividend or original arrival DTO differs", arrival, want)
	}
	if Get(r, 1164) != duration || Get(r, 2164) != 21 || Get(r, 6164) != 0 || Get(r, 3164) != 0 || Get(r, 12164) != 150 || Get(r, 35164) != 300 || Get(r, Key(8164, 21)) != 1 || Get(r, 18164) != 7 {
		t.Fatal("delayed arrival did not persist bounded clock, city or distance")
	}
	before, _ = json.Marshal(r)
	if _, err := e.SongTravel(r, "arriveCity", nil, 0); !IsRefusal(err) {
		t.Fatal("arrival replay paid twice", err)
	}
	after, _ = json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("arrival replay mutated assets")
	}
}

func TestSongTravelRecoveryAndInvalidPathsCannotMintOrPartiallySpend(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "song-travel-refusal")
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 0 {
		t.Fatal("first sync invented initial energy")
	}
	now += 599
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 0 {
		t.Fatal("partial recovery interval minted energy")
	}
	now++
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 1800 {
		t.Fatal("original 600-second recovery step not applied")
	}
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 1800 {
		t.Fatal("same interval recovered twice")
	}
	now += 86400 * 20
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 720000 {
		t.Fatal("offline recovery exceeded/lost cap")
	}
	deny := func(op string, path []int64, count int64) {
		t.Helper()
		before, _ := json.Marshal(r)
		if _, err := e.SongTravel(r, op, path, count); !IsRefusal(err) {
			t.Fatal("expected refusal", op, path, err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal("refusal changed original role")
		}
	}
	deny("moveToCity", nil, 0)
	deny("moveToCity", []int64{19, 21}, 0)
	deny("moveToCity", []int64{21, 19}, 0)
	deny("moveToCity", []int64{21, 22}, 0) // Connected but longer than native shortest route.
	deny("moveToCity", []int64{20}, 0)
	deny("moveToCity", []int64{9999}, 0)
	r.Set(12164, 599)
	deny("moveToCity", []int64{21}, 0)
	r.Set(12164, 0)
	r.Set(50164, -1)
	deny("moveToCity", []int64{21}, 0)
	r.Set(50164, 0)
	if _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	deny("moveToCity", []int64{22}, 0)
	deny("speedUp", nil, 25201)
	deny("speedUp", nil, 0)
	r.Set(Key(13005, 154000), 0)
	deny("speedUp", nil, 1)
	r.Set(Key(13005, 154000), 720000) // Restore this isolated test's recovered allowance.
	if _, err := e.SongTravel(r, "speedUp", nil, 25200); err != nil {
		t.Fatal(err)
	}
	deny("speedUp", nil, 1)
	if _, err := e.SongTravel(r, "arriveCity", nil, 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 720000-25200 {
		t.Fatal("full speed-up consumed wrong real energy")
	}
	now += 600
	if err := e.SongTravelSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 154000)) != 720000-25200+1800 {
		t.Fatal("full-cap recovery banked extra offline intervals")
	}
}

func TestSongTravelConcurrentDepartureSpeedArrivalRollbackAndReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	account := fmt.Sprintf("song-trip-race-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songTravelRole(t, e, account)
		if err := e.Grant(r, NewAward(), 154000, 25200); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	race := func(op string, path []int64, count int64) {
		t.Helper()
		results := make(chan error, 8)
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongTravel(r, op, path, count); return err })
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
			t.Fatal("trip lifecycle applied repeatedly", op, success)
		}
	}
	race("moveToCity", []int64{21}, 0)
	opened := open()
	defer opened.Close()
	saved, err := opened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, 6164) != 21 || Get(saved, 12164) != 150 {
		t.Fatal("active journey lost on store reopen", err)
	}
	before, _ := json.Marshal(saved)
	injected := errors.New("injected speed transaction failure")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTravel(r, "speedUp", nil, 25200); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, err = opened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("speed rollback changed energy/deadline")
	}
	race("speedUp", nil, 25200)
	saved, err = opened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ = json.Marshal(saved)
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongTravel(r, "arriveCity", nil, 0); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, err = opened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ = json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("arrival rollback changed city/dividend")
	}
	race("arriveCity", nil, 0)
	saved, err = opened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, 2164) != 21 || Get(saved, 6164) != 0 || Get(saved, Key(6005, 154000)) != 25200 || Get(saved, Key(8164, 21)) != 1 || Get(saved, 35164) != 300 {
		t.Fatal("committed trip lifecycle lost on reopen", err)
	}
}
