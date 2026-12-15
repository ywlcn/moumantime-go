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

func songAutomaticRole(t *testing.T, e *Engine, account string) *storage.Role {
	r := songMarketRole(t, e, account)
	r.Set(Key(2004, 5913), 1)
	r.Set(Key(2096, 5), 1)
	r.Set(19164, e.Sec()-9*86400)
	if err := e.SongAutoConfig(r, "setAutoBuyCityAndGoods", 1, nil, []SongAutoCity{{19, []int64{66}, []int64{10}}, {21, []int64{75}, []int64{10}}}); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestSongAutoRunRealTradeArrivalStopAndResult(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songAutomaticRole(t, e, "auto-real")
	call := func(op string) (any, error) { return e.SongAutoRun(r, op, 1, false, []int64{19, 21, 19}) }
	if _, err := call("setAutoRunning"); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	if _, err := e.SongAutoRun(r, "autoTick", 0, false, []int64{19, 22, 19}); !IsRefusal(err) {
		t.Fatal("forged route", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("bad path mutated")
	}
	money := Get(r, Key(13005, 154002))
	if _, err := call("autoTick"); err != nil {
		t.Fatal(err)
	}
	if Get(r, 6164) != 21 || Get(r, 11164) <= 0 || Get(r, Key(13005, 154002)) >= money {
		t.Fatal("auto did not buy real cargo and depart")
	}
	now = Get(r, 3164) + Get(r, 4164)
	out, err := call("autoTick")
	if err != nil {
		t.Fatal(err)
	}
	result := out.(*SongAutoResult)
	if result.ArriveCount != 1 || Get(r, 57164) != 1 || Get(r, 2164) != 21 || Get(r, 38164) <= 0 || Get(r, 60164) != result.Profit {
		t.Fatal("arrival/sale/report missing", result)
	}
	savedDistance := Get(r, 56164)
	if savedDistance <= 0 {
		t.Fatal("no actual distance")
	}
	if _, err := call("stopAutoRunning"); err != nil {
		t.Fatal(err)
	}
	if Get(r, 54164) != 0 || Get(r, 56164) != savedDistance {
		t.Fatal("stop erased result")
	}
	if _, err := call("seeAutoResult"); err != nil {
		t.Fatal(err)
	}
	if Get(r, 56164) != 0 || Get(r, 57164) != 0 {
		t.Fatal("acknowledgement did not clear report")
	}
}
func TestSongAutoRunAssistantEnergyReserveExpiryAndOffline(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songAutomaticRole(t, e, "auto-assistant")
	r.Set(13161, 1)
	r.Set(Key(13005, 154000), 4000)
	out, err := e.SongAutoRun(r, "assistantAutoRun", 1, false, []int64{19, 21, 19})
	if err != nil {
		t.Fatal(err)
	}
	x := out.(*SongAutoResult)
	if x.SpeedSec != 400 || x.StopReason != 6 || Get(r, Key(13005, 154000)) != 3600 || Get(r, 6164) == 0 || Get(r, 54164) != 0 {
		t.Fatal("assistant reserve or actual journey wrong", x)
	}
	r = songAutomaticRole(t, e, "auto-offline")
	if _, err = e.SongAutoRun(r, "setAutoRunning", 1, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SongAutoRun(r, "autoTick", 0, false, []int64{19, 21, 19}); err != nil {
		t.Fatal(err)
	}
	first := Get(r, 3164) + Get(r, 4164)
	now = first + 1
	out, err = e.SongAutoRun(r, "autoTick", 0, false, []int64{19, 21, 19})
	if err != nil {
		t.Fatal(err)
	}
	if out.(*SongAutoResult).ArriveCount != 1 || Get(r, 3164) != first {
		t.Fatal("offline departure did not continue actual arrival time", out, Get(r, 3164), first)
	}
	r.Set(Key(2096, 5), 0)
	r.Set(Key(1096, 5), now-1)
	out, err = e.SongAutoRun(r, "autoTick", 0, false, []int64{19, 21, 19})
	if err != nil || out.(*SongAutoResult).StopReason != 8 || Get(r, 54164) != 0 {
		t.Fatal("expired privilege kept running", out, err)
	}
}
func TestSongAutoRunAutomaticSelectionManualSpeedAndInvestment(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := songAutomaticRole(t, e, "auto-selection")
	if _, err := e.SongAutoRun(r, "setAutoRunning", 0, true, nil); err != nil {
		t.Fatal(err)
	}
	r.Set(62164, true)
	beforeMoney := Get(r, Key(13005, 154002))
	if _, err := e.SongAutoRun(r, "autoTick", 0, true, nil); err != nil {
		t.Fatal(err)
	}
	if Get(r, 6164) == 0 || Get(r, 11164) <= 0 || Get(r, Key(13005, 154002)) >= beforeMoney || Get(r, Key(64164, 19)) <= 0 {
		t.Fatal("automatic real cargo/destination/investment missing", Get(r, 6164), Get(r, 11164), Get(r, 63164))
	}
	r.Set(Key(13005, 154000), 1000)
	beforeBegin := Get(r, 3164)
	if _, err := e.SongTravel(r, "speedUp", nil, 10); err != nil {
		t.Fatal("native speed-up refused automatic trip", err)
	}
	if Get(r, 3164) != beforeBegin-10 || Get(r, 58164) != 10 || Get(r, Key(13005, 154000)) != 990 {
		t.Fatal("automatic speed report differs from actual charge")
	}
	if _, err := e.SongAutoRun(r, "seeAutoResult", 0, false, nil); !IsRefusal(err) {
		t.Fatal("running report cleared", err)
	}
	if _, err := e.SongAutoRun(r, "stopAutoRunning", 0, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SongAutoRun(r, "seeAutoResult", 0, false, nil); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(64164, 19)) != 0 {
		t.Fatal("investment report not acknowledged")
	}
}

func TestSongAutoRunConcurrentTickRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1900000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	account := fmt.Sprintf("song-auto-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return songAutomaticRole(t, e, account) }
	_, err := a.Transaction(account, initial, func(r *storage.Role) error { _, err := e.SongAutoRun(r, "setAutoRunning", 1, false, nil); return err })
	if err != nil {
		t.Fatal(err)
	}
	tick := func(r *storage.Role) error {
		_, err := e.SongAutoRun(r, "autoTick", 0, false, []int64{19, 21, 19})
		return err
	}
	saved, _ := b.LoadOrCreate(account, initial)
	before, _ := json.Marshal(saved)
	injected := errors.New("after real trade")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := tick(r); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	saved, _ = b.LoadOrCreate(account, initial)
	after, _ := json.Marshal(saved)
	if string(before) != string(after) {
		t.Fatal("failed commit leaked trade")
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := s.Transaction(account, initial, tick)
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
	if err != nil || Get(saved, 37164) != 10 || Get(saved, 6164) != 21 {
		t.Fatal("concurrent duplicate purchase/departure", err, Get(saved, 37164))
	}
}
