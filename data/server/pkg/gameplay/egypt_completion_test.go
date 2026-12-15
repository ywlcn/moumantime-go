package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestEgyptTrialExpiryProductionAndNoRenew(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptRiverDailyRole(e)
	if err := e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	base, err := e.EgyptProps(r, 804)
	if err != nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, 122002))
	if err = e.TryEgyptPrivilege(r); err != nil {
		t.Fatal(err)
	}
	end := Get(r, Key(1096, 4))
	boosted, _ := e.EgyptProps(r, 804)
	if end != e.Sec()+600 || Get(r, Key(3096, 4)) == 0 || boosted[415] <= base[415] {
		t.Fatal("trial no functional boost", end, base, boosted)
	}
	*now = now.Add(700 * time.Second)
	if err = e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	want := (int64(math.Floor(boosted[415]*1000))*600 + int64(math.Floor(base[415]*1000))*100) / 1000
	if got := Get(r, Key(13005, 122002)) - before; got != want {
		t.Fatalf("expiry segment output %d want %d", got, want)
	}
	if err = e.TryEgyptPrivilege(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1096, 4)) != end || Get(r, Key(3096, 4)) != 0 || Get(r, Key(2096, 4)) != 0 {
		t.Fatal("trial renewed or paid eligibility fabricated")
	}
}

func TestEgyptAutoRecruitCostsCapacityExpiryAndNoDuplicate(t *testing.T) {
	e, now := egyptTestEngine(t)
	r := egyptTestRole()
	r.Set(Key(20113, 801), 1)
	r.Set(Key(13005, e.Config.Constants.N("EGYPT_SUMMON_COST_ITEM")), 1000000)
	if err := e.TryEgyptPrivilege(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(3096, 4)) == 0 {
		t.Fatal("trial must work before mission unlock")
	}
	if err := e.ToggleEgyptAutoSummon(r, 801); err != nil {
		t.Fatal(err)
	}
	if e.egyptSummonPending(r, 801) <= 0 {
		t.Fatal("enabled but no actual queue")
	}
	after := Get(r, Key(13005, e.Config.Constants.N("EGYPT_SUMMON_COST_ITEM")))
	if after >= 1000000 {
		t.Fatal("free automatic recruitment")
	}
	*now = now.Add(610 * time.Second)
	if err := e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(38113, 801)) <= 0 || Get(r, Key(26113, 801)) != 0 {
		t.Fatal("offline or expiry not applied")
	}
	before, _ := json.Marshal(r)
	if err := e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	afterBytes, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, afterBytes) {
		t.Fatal("same-clock sync duplicates queue or population")
	}
	if err := e.ToggleEgyptAutoSummon(r, 801); !IsRefusal(err) {
		t.Fatal("expired recruitment allowed", err)
	}
}

func TestEgyptAutoBuildRealWorkAndFailedCandidateRollback(t *testing.T) {
	e, _ := egyptTestEngine(t)
	r := egyptRiverDailyRole(e)
	r.Set(Key(2096, 4), true)
	for _, item := range []int64{122001, 122002, 122003, 122004, 122005, 122006} {
		r.Set(Key(13005, item), 1000000)
	}
	if err := e.EgyptSync(r); err != nil {
		t.Fatal(err)
	}
	old := Get(r, Key(20113, 804))
	out, err := e.AutoUpgradeEgyptBuildings(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 || Get(r, Key(20113, 804)) != old+1 {
		t.Fatal("no real building upgrade", out)
	}
	for _, v := range out {
		if v.ToLv != v.FromLv+1 || Get(r, Key(20113, v.BuildTid)) != v.ToLv {
			t.Fatal("false report", v)
		}
	}
	poor := egyptRiverDailyRole(e)
	poor.Set(Key(2096, 4), true)
	poor.Set(Key(38113, 801), 0)
	// Workshop fees may be affordable but workers are absent: candidate must roll back.
	poor.Set(Key(21113, 804), 0)
	poor.Set(Key(38113, 804), 0)
	if err = e.EgyptSync(poor); err != nil {
		t.Fatal(err)
	}
	pre := Get(poor, Key(13005, 122002))
	child := Get(poor, Key(21113, 804))
	_, err = e.AutoUpgradeEgyptBuildings(poor)
	if err != nil {
		t.Fatal(err)
	}
	if Get(poor, Key(21113, 804)) != child || Get(poor, Key(13005, 122002)) != pre {
		t.Fatal("failed worker candidate leaked workshop fee")
	}
}

func TestEgyptCompletionMySQLConcurrentTrialRollbackReopen(t *testing.T) {
	e, now := egyptTestEngine(t)
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg != "" {
			s, err = storage.OpenConfig(cfg)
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
	if cfg != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("egypt-completion-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := egyptRiverDailyRole(e)
		r.Set(Key(38113, 801), 10)
		r.Set(Key(13005, e.Config.Constants.N("EGYPT_SUMMON_COST_ITEM")), 1000000)
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		return r
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Transaction(account, initial, e.TryEgyptPrivilege); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 40113) != 1 || Get(r, Key(1096, 4)) != e.Sec()+600 {
		t.Fatal("concurrent duplicate trial")
	}
	before, _ := json.Marshal(r)
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.ToggleEgyptAutoSummon(r, 801); err != nil {
			return err
		}
		if e.egyptSummonPending(r, 801) == 0 {
			return Deny("fixture did not actually purchase queue")
		}
		return errors.New("injected commit abort")
	})
	if err == nil || IsRefusal(err) {
		t.Fatal("queue did not reach rollback", err)
	}
	reopened := open()
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(r)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("rollback lost cost or queue atomicity")
	}
	if _, err = reopened.Transaction(account, initial, func(r *storage.Role) error { return e.ToggleEgyptAutoSummon(r, 801) }); err != nil {
		t.Fatal(err)
	}
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	expected := egyptAutoClone(r)
	*now = now.Add(6 * time.Second)
	if err = e.EgyptSync(expected); err != nil {
		t.Fatal(err)
	}
	errs = make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.Transaction(account, initial, e.EgyptSync); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	r, err = reopened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(expected.Attributes)
	got, _ := json.Marshal(r.Attributes)
	if !reflect.DeepEqual(want, got) {
		t.Fatal("concurrent automatic queue duplicated costs/population or changed production")
	}
}
