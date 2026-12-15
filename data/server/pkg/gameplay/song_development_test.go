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

func songTestRole(t *testing.T, e *Engine, id int64, account string) *storage.Role {
	t.Helper()
	r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
	r.Set(Key(2004, 5901), 1)
	r.Set(5001, 1)
	r.Set(Key(2004, 5909), 1)
	if err := e.Grant(r, NewAward(), 154002, 100000); err != nil {
		t.Fatal(err)
	}
	if err := e.SongRefresh(r); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestSongDevelopmentRealCostsConditionsEffectsAndCarStatistics(t *testing.T) {
	e := ployTestEngine(t)
	r := songTestRole(t, e, 51, "song-real")
	call := func(op string, args gameconfig.Row) any {
		t.Helper()
		out, err := e.SongDevelopment(r, op, args)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return out
	}
	if Get(r, 2164) != 19 || Get(r, 14164) != 1 || Get(r, Key(7164, 4)) != 1 || Get(r, Key(73164, 20)) != 0 {
		t.Fatal("original bootstrap city/area/car unavailable")
	}
	var giant int64
	for _, row := range e.Config.Tables["Giant"] {
		if row.N("soldier_type") == 1 {
			giant = row.N("tid")
			break
		}
	}
	if giant == 0 {
		t.Fatal("original giant type missing")
	}
	r.Set(Key(1022, giant), 1)
	r.Set(Key(2022, giant), 1)
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	before, err := e.combatGiant(r, giant, 1)
	if err != nil {
		t.Fatal(err)
	}
	money := Get(r, Key(13005, 154002))
	call("upgradeTitle", nil)
	if Get(r, 21164) != 1 || Get(r, Key(13005, 154002)) != money {
		t.Fatal("title condition upgrade invented a cost or failed")
	}
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	after, err := e.combatGiant(r, giant, 1)
	if err != nil {
		t.Fatal(err)
	}
	if after.Attack <= before.Attack || after.HP <= before.HP {
		t.Fatal("persisted title soldier skill did not affect actual combat giant", before, after)
	}
	call("upgradeTitle", nil)
	if err := e.UnlockModule(r, 5915); err != nil {
		t.Fatal("qualified title-two remote investment unlock", err)
	}
	cost := int64(0)
	for _, city := range e.Config.Tables["SongCity"] {
		if city.N("area") != 4 {
			continue
		}
		for level := int64(0); level < 2; level++ {
			cost += e.songRow("SongCityInvest", "type", city.N("type"), level).N("cost_count")
		}
		call("invest", gameconfig.Row{"tid": city.N("tid"), "value": int64(2)})
	}
	call("upgradeArea", gameconfig.Row{"tid": int64(4)})
	for level := int64(2); level < 5; level++ {
		cost += e.songRow("SongCityInvest", "type", e.Config.Get("SongCity", 19).N("type"), level).N("cost_count")
	}
	call("invest", gameconfig.Row{"tid": int64(19), "value": int64(3)})
	if Get(r, Key(9164, 19)) != 5 || Get(r, Key(13005, 154002)) != money-cost || Get(r, 25164) != cost {
		t.Fatal("investment batch did not use actual current-level sum")
	}
	value, handled, err := e.SongValue(r, 248, []any{int64(20), int64(4)})
	if err != nil || !handled || value != 20 {
		t.Fatal("real investment market share missing", value, err)
	}
	if Get(r, Key(32164, 4)) != 1 {
		t.Fatal("qualified area did not upgrade")
	}
	// All three real home-area cities supply the original reputation threshold.
	call("upgradeTitle", nil)
	call("unlockArea", gameconfig.Row{"tid": int64(9)})
	r.Set(2164, 20)
	baseStats, err := e.SongCarAttributes(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range e.Config.Tables["SongCarPart"] {
		call("upgradeCarPart", gameconfig.Row{"tid": part.N("tid")})
	}
	partStats, err := e.SongCarAttributes(r)
	if err != nil {
		t.Fatal(err)
	}
	if partStats.Speed <= baseStats.Speed || partStats.Heavy <= baseStats.Heavy || partStats.Durability <= baseStats.Durability || partStats.Bargain <= baseStats.Bargain {
		t.Fatal("part skills did not affect actual vehicle statistics", baseStats, partStats)
	}
	carCost := e.Config.Get("SongCarLv", 1).N("cost_count")
	oldMoney := Get(r, Key(13005, 154002))
	call("upgradeCar", nil)
	if Get(r, 14164) != 2 || Get(r, Key(13005, 154002)) != oldMoney-carCost || Get(r, 23164) != carCost {
		t.Fatal("actual car upgrade cost/projection failed")
	}
	upStats, err := e.SongCarAttributes(r)
	if err != nil {
		t.Fatal(err)
	}
	if upStats.Speed <= partStats.Speed || upStats.Heavy <= partStats.Heavy {
		t.Fatal("car rate skills had no real consumer", partStats, upStats)
	}
	r.Set(12164, 100)
	oldMoney = Get(r, Key(13005, 154002))
	response := call("repairCar", gameconfig.Row{"count": int64(20)})
	row := e.Config.Get("SongCarLv", 2)
	repairCost := (row.N("repair_fixed_cost_count") + 20*row.N("repair_cost_count")) * (1000 - upStats.RepairReduction) / 1000
	if response != int64(0) || Get(r, 12164) != 80 || Get(r, Key(13005, 154002)) != oldMoney-repairCost || Get(r, 46164) != 1 || Get(r, 50164) != 0 {
		t.Fatal("paid repair did not consume original cost and restore real durability")
	}
	power, err := e.SongPower(r)
	if err != nil || power <= 0 || Get(r, 43164) != power {
		t.Fatal("song durable power missing", power, err)
	}
}

func TestSongDevelopmentFirstNaturalUnlockInitializesBeforeLogin(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 52, Account: "song-first-unlock", Attributes: map[string]any{}}
	r.Set(5001, 1751)
	r.Set(1007, 13)
	r.Set(3061, e.Sec()-365*86400)
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2004, 5901)) != 1 || Get(r, 2164) != 19 || Get(r, 14164) != 1 || Get(r, Key(73164, 19)) != 1 {
		t.Fatal("first naturally unlocked Song login lacks original city/car projection")
	}
	for _, part := range e.Config.Tables["SongCarPart"] {
		if Get(r, Key(15164, part.N("tid"))) != 1 {
			t.Fatal("first login missing initial car part", part.N("tid"))
		}
	}
	opened := Get(r, 19164)
	if err := e.Sync(r); err != nil || Get(r, 19164) != opened {
		t.Fatal("repeat login changed Song opening time", err)
	}
}

func TestSongDevelopmentRefusalsDoNotPartiallyMutate(t *testing.T) {
	e := ployTestEngine(t)
	r := songTestRole(t, e, 61, "song-refusals")
	refuse := func(op string, args gameconfig.Row) {
		t.Helper()
		before, _ := json.Marshal(r)
		if _, err := e.SongDevelopment(r, op, args); !IsRefusal(err) {
			t.Fatal(op, "did not refuse", err)
		}
		after, _ := json.Marshal(r)
		if string(before) != string(after) {
			t.Fatal(op, "partially changed refused request")
		}
	}
	refuse("unlockArea", gameconfig.Row{"tid": int64(9)})
	refuse("upgradeArea", gameconfig.Row{"tid": int64(4)})
	refuse("invest", gameconfig.Row{"tid": int64(19), "value": int64(6)})
	refuse("invest", gameconfig.Row{"tid": int64(20), "value": int64(1)})
	refuse("upgradeCar", nil)
	refuse("upgradeCarPart", gameconfig.Row{"tid": int64(999)})
	r.Set(12164, 100)
	refuse("repairCar", gameconfig.Row{"count": int64(101)})
	r.Set(Key(13005, 154002), 100)
	refuse("invest", gameconfig.Row{"tid": int64(19), "value": int64(1)})
	refuse("repairCar", gameconfig.Row{"count": int64(20)})
	r.Set(6164, 20)
	refuse("upgradeTitle", nil)
	r.Set(6164, 0)
	r.Set(Key(2004, 5901), 0)
	refuse("upgradeTitle", nil)
}

func TestSongDevelopmentConcurrentSingleAffordableUpgradeRollbackAndReopen(t *testing.T) {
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
	nonce := time.Now().UnixNano()
	account := fmt.Sprintf("song-concurrent-%d", nonce)
	initial := func() *storage.Role {
		r := songTestRole(t, e, nonce%1000000000+1000, account)
		r.Set(14164, 3) // Higher part cap leaves money, rather than the cap, as the contention boundary.
		r.Set(Key(13005, 154002), 12500)
		return r
	}
	if _, err := a.Transaction(account, initial, func(*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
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
			_, err := s.Transaction(account, initial, func(r *storage.Role) error {
				_, err := e.SongDevelopment(r, "upgradeCarPart", gameconfig.Row{"tid": int64(1)})
				return err
			})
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
		t.Fatal("single affordable original part cost applied more than once", success)
	}
	before, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(before)
	injected := errors.New("injected song transaction rollback")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.Grant(r, NewAward(), 154002, 100000); err != nil {
			return err
		}
		if _, err := e.SongDevelopment(r, "upgradeCarPart", gameconfig.Row{"tid": int64(2)}); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	reopen := open()
	defer reopen.Close()
	got, err := reopen.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := json.Marshal(got)
	if string(snapshot) != string(actual) || Get(got, Key(15164, 1)) != 2 || Get(got, Key(15164, 2)) != 1 || Get(got, Key(13005, 154002)) != 10000 {
		t.Fatal("song cost/upgrade rollback or storage reopen failed")
	}
}
