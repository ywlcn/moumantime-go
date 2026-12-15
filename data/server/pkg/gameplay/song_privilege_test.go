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

func TestSongPrivilegeConcurrentTrialInvestmentRollbackAndReopen(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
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
	account := fmt.Sprintf("song-priv-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := songMarketRole(t, e, account)
		r.Set(Key(2004, 5911), 1)
		r.Set(19164, e.Sec()-9*86400)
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
			_, err := s.Transaction(account, initial, e.TrySongPrivilege)
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	n := 0
	for err := range results {
		if err == nil {
			n++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("trial started repeatedly", n)
	}
	saved, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(saved)
	injected := errors.New("after investment payment")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if _, err := e.SongAssistantInvest(r); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, err = b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("investment rollback changed money/levels")
	}
	results = make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongAssistantInvest(r); return err })
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	saved, err = reopened.LoadOrCreate(account, initial)
	if err != nil || Get(saved, 45164) != 1 || Get(saved, Key(1096, 5)) <= e.Sec() || Get(saved, Key(9164, 19)) <= 0 || Get(saved, 25164) <= 0 || Get(saved, Key(13005, 154002))+Get(saved, 25164) != 100000 {
		t.Fatal("trial or investment lost/duplicated", err)
	}
}

func TestSongPrivilegeRealEffectsExpiryAndPaidAutomaticRepair(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songTravelRole(t, e, "song-privilege")
	if err := e.TrySongPrivilege(r); !IsRefusal(err) {
		t.Fatal("locked trial accepted", err)
	}
	r.Set(Key(2004, 5911), 1)
	if err := e.TrySongPrivilege(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1096, 5)) != now+600 || Get(r, 45164) != 1 {
		t.Fatal("trial deadline")
	}
	before, _ := json.Marshal(r)
	if err := e.TrySongPrivilege(r); !IsRefusal(err) {
		t.Fatal("trial reused", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("trial retry extended deadline")
	}
	effects, err := e.songMarketEffects(r)
	if err != nil || effects[6334] != 100 || effects[6335] != 100 {
		t.Fatal("real privilege effects absent", effects[6334], effects[6335], err)
	}
	r.Set(12164, 500)
	r.Set(5164, true)
	money := Get(r, Key(13005, 154002))
	if _, err := e.SongTravel(r, "moveToCity", []int64{21}, 0); err != nil {
		t.Fatal(err)
	}
	if Get(r, 12164) != 150 || Get(r, Key(13005, 154002)) != money-600 || Get(r, 46164) != 1 {
		t.Fatal("auto repair did not fully pay actual repair cost")
	}
	now += Get(r, 4164)
	out, err := e.SongTravel(r, "arriveCity", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	a := out.(*SongArrival)
	if a.RepairValue != 500 || a.RepairCost != 600 {
		t.Fatal("actual repair receipt missing", a)
	}
	if Get(r, 5164) != 0 {
		t.Fatal("expired trial did not clear repair flag")
	}
	effects, err = e.songMarketEffects(r)
	if err != nil || effects[6334] != 0 || effects[6335] != 0 {
		t.Fatal("expired privilege retained effects", err)
	}
	if err = e.TrySongPrivilege(r); !IsRefusal(err) {
		t.Fatal("expired trial reusable", err)
	}
}

func TestSongAssistantInvestmentRealCostsLimitsAndReport(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songMarketRole(t, e, "song-assistant-invest")
	if _, err := e.SongAssistantInvest(r); !IsRefusal(err) {
		t.Fatal("early assistant accepted", err)
	}
	r.Set(19164, now-9*86400)
	before := Get(r, Key(13005, 154002))
	out, err := e.SongAssistantInvest(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.CityList) != 1 || out.CityList[0].Tid != 19 || out.CityList[0].FromLv != 0 || out.CityList[0].ToLv <= 0 || out.CostMoney <= 0 || before-Get(r, Key(13005, 154002)) != out.CostMoney || Get(r, 25164) != out.CostMoney {
		t.Fatal("investment payment/report mismatch", out)
	}
	city := e.Config.Get("SongCity", 19)
	area := e.songRow("SongAreaLv", "area", city.N("area"), 0)
	if out.CityList[0].ToLv > area.N("invest_max_lv") {
		t.Fatal("area cap bypassed")
	}
	r.Set(6164, 21)
	beforeJSON, _ := json.Marshal(r)
	if _, err = e.SongAssistantInvest(r); !IsRefusal(err) {
		t.Fatal("travelling investment accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(beforeJSON) != string(after) {
		t.Fatal("refusal mutated role")
	}
}
