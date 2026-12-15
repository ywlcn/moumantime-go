package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func buildRemainingEngine(t *testing.T) *Engine {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC) }}
}

func buildRemainingRole() *storage.Role {
	r := &storage.Role{ID: 123, Account: "build-remaining", Attributes: map[string]any{}}
	r.Set(5001, 10)
	r.Set(Key(3020, 301), 1)
	r.Set(Key(2020, 301), 1)
	r.Set(Key(13005, 110005), 10000)
	r.Set(Key(13005, 100001), 1000000)
	r.Set(Key(13005, 100002), 1000000)
	r.Set(Key(13005, 100003), 1000000)
	r.Set(Key(13005, 101000), 10000)
	r.Set(Key(14020, 1), 1)
	return r
}

func TestBuildRemainingOneKeyBatchRollbackReopen(t *testing.T) {
	e := buildRemainingEngine(t)
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := buildRemainingRole
	var cost map[string]int64
	r, err := s.Transaction("batch", initial, func(r *storage.Role) error {
		var err error
		cost, err = e.BuildOneKey(r, 301, 2, 0, false)
		return err
	})
	if err != nil || Get(r, Key(2020, 301)) != 3 || cost["110005"] != 120 {
		t.Fatalf("batch: %v %+v %+v", err, r, cost)
	}
	before, _ := json.Marshal(r)
	if _, err := s.Transaction("batch", initial, func(r *storage.Role) error {
		_, err := e.BuildOneKey(r, 301, 20, 0, false)
		return err
	}); !IsRefusal(err) {
		t.Fatal("partial batch should refuse", err)
	}
	opened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	loaded, err := opened.LoadOrCreate("batch", initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(loaded)
	if string(before) != string(after) {
		t.Fatal("failed multi-level operation partially persisted")
	}
	if _, err := s.Transaction("batch", initial, func(r *storage.Role) error {
		if _, err := e.BuildOneKey(r, 301, 1, 0, false); err != nil {
			return err
		}
		return errors.New("injected durable boundary failure")
	}); err == nil {
		t.Fatal("injected failure missing")
	}
	loaded, _ = s.LoadOrCreate("batch", initial)
	after, _ = json.Marshal(loaded)
	if string(before) != string(after) {
		t.Fatal("injected failure leaked state")
	}
}

func TestWorkCardSplitsAcrossResources(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	builds := []int64{}
	seen := map[int64]bool{}
	for _, b := range e.Config.Tables["Build"] {
		if b.N("type") != 2 || seen[b.N("res_tid")] {
			continue
		}
		seen[b.N("res_tid")] = true
		builds = append(builds, b.N("tid"))
		if len(builds) == 3 {
			break
		}
	}
	if len(builds) != 3 {
		t.Fatal("need three producers")
	}
	for _, id := range builds {
		r.Set(Key(3020, id), 1)
		r.Set(Key(2020, id), 1)
		r.Set(Key(4020, id), 50)
	}
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	targets := []int64{}
	counts := []int64{1, 1, 1}
	for _, id := range builds {
		props, err := e.productionProps(r, id)
		if err != nil || props[213] <= 0 {
			t.Fatalf("build %d has no output %v %v", id, props[213], err)
		}
		targets = append(targets, e.Config.Get("Build", id).N("res_tid"))
	}
	r.Set(Key(13005, 110178), 4)
	before := map[int64]int64{}
	for _, res := range targets {
		before[res] = Get(r, Key(13005, res))
	}
	if _, err := e.UseItem(r, 110178, 3, targets, counts); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110178)) != 1 {
		t.Fatal("card spend", Get(r, Key(13005, 110178)))
	}
	for _, res := range targets {
		if Get(r, Key(13005, res)) <= before[res] {
			t.Fatal("resource not granted", res)
		}
	}
	if _, err := e.UseItem(r, 110178, 1, []int64{builds[0]}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestBuildRemainingOneKeyFactoryAndResourceModes(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(Key(3020, 401), 1)
	r.Set(Key(2020, 401), 1)
	r.Set(Key(13005, 100000), 1000)
	r.Set(5002, 1000)
	if _, err := e.BuildOneKey(r, 401, 1, 0, false); err != nil {
		t.Fatal(err)
	}
	f := e.Factory(401)
	if Get(r, Key(27020, f.N("tid"))) != e.BuildLevel(401, 1).N("factory_lv_limit") || Get(r, Key(4020, 401)) <= 0 {
		t.Fatal("one-key did not upgrade factory and assign available workers")
	}
	for _, mode := range []int64{1, 2} {
		r := buildRemainingRole()
		r.Set(Key(2020, 301), 4)
		r.Set(Key(13005, 100001), 0)
		r.Set(Key(3020, 402), 1)
		r.Set(Key(2020, 402), 1)
		r.Set(Key(4020, 402), 100)
		r.Set(Key(13005, 110178), 100)
		cost, err := e.BuildOneKey(r, 301, 1, mode, false)
		if err != nil || Get(r, Key(2020, 301)) != 5 {
			t.Fatalf("mode %d: %v", mode, err)
		}
		payment := "101000"
		if mode == 2 {
			payment = "110178"
		}
		if cost[payment] <= 0 || cost["100001"] != 0 || cost["110005"] != 210 {
			t.Fatalf("mode %d returns incorrect net cost: %+v", mode, cost)
		}
	}
}

func TestBuildRemainingElectricalProductionLoadAndPriority(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(Key(3020, 609), 1)
	r.Set(Key(2020, 609), 1)
	r.Set(Key(3020, 401), 1)
	r.Set(Key(2020, 401), 1)
	r.Set(Key(4020, 401), 100)
	base, err := e.productionProps(r, 401)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.SetBuildElectrical(r, 401, false); err != nil {
		t.Fatal(err)
	}
	active, err := e.productionProps(r, 401)
	if err != nil || active[213] <= base[213] || math.Abs(active[213]/base[213]-1.6) > 1e-8 {
		t.Fatalf("power failed to change production: %v %.4f %.4f", err, base[213], active[213])
	}
	if err := e.SetBuildElectrical(r, 401, true); err != nil || Get(r, Key(24020, 401)) != 1 {
		t.Fatal("priority", err)
	}
	// Overload on a level change uses the documented priority then tid policy.
	r.Set(Key(3020, 403), 1)
	r.Set(Key(2020, 403), 1)
	r.Set(Key(23020, 403), 1)
	original := e.BuildLevel(403, 1)["electrical"]
	e.BuildLevel(403, 1)["electrical"] = int64(1000)
	defer func() { e.BuildLevel(403, 1)["electrical"] = original }()
	if err := e.SyncBuildRemaining(r); err != nil || Get(r, Key(23020, 401)) == 0 || Get(r, Key(23020, 403)) != 0 {
		t.Fatal("load limit or priority not respected", err)
	}
	if err := e.SetBuildElectrical(r, 403, false); !IsRefusal(err) {
		t.Fatal("overload should refuse", err)
	}
	if err := e.SetBuildElectrical(r, 401, false); err != nil || Get(r, Key(23020, 401)) != 0 {
		t.Fatal("disable", err)
	}
	if err := e.SetBuildElectrical(r, 401, true); err != nil || Get(r, Key(24020, 401)) != 0 {
		t.Fatal("clear priority after disabling", err)
	}
}

func TestBuildRemainingHomelessReplayWindowAndProductionExpiry(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(Key(2004, 6128), 1)
	r.Set(Key(13005, 100000), 350000)
	r.Set(5002, 300000)
	if err := e.TriggerBuildHomeless(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 17002) != 1 || Get(r, 18002) != 0 {
		t.Fatal("incorrect initial tier or progress")
	}
	if err := e.ClaimBuildHomeless(r); !IsRefusal(err) {
		t.Fatal("unearned reward accepted", err)
	}
	r.Set(5002, 340000)
	if err := e.TriggerBuildHomeless(r); err != nil {
		t.Fatal("duplicate trigger", err)
	}
	if err := e.ClaimBuildHomeless(r); err != nil {
		t.Fatal("claim", err)
	}
	end := Get(r, Key(1096, 7))
	if end != e.Sec()+3600 || Get(r, 18002) != 40000 {
		t.Fatal("wrong reward or reset progress", end, Get(r, 18002))
	}
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now+20, 0) }
	if err := e.ClaimBuildHomeless(r); err != nil || Get(r, Key(1096, 7)) != end {
		t.Fatal("duplicate claim extended reward", err)
	}
	r.Set(Key(3020, 401), 1)
	r.Set(Key(2020, 401), 1)
	r.Set(Key(4020, 401), 100)
	boost, _ := e.productionPropsAt(r, 401, end-1)
	base, _ := e.productionPropsAt(r, 401, end)
	if math.Abs(boost[213]/base[213]-1.2) > 1e-8 {
		t.Fatalf("homeless production bonus mismatch %.4f %.4f", boost[213], base[213])
	}
	amount, err := e.productionAmount(r, 401, end-10, end+10, 0)
	want := int64(math.Floor(boost[213]*1000))*10 + int64(math.Floor(base[213]*1000))*10
	if err != nil || amount != want {
		t.Fatalf("expiry integration %v %d want %d", err, amount, want)
	}
	e.Now = func() time.Time { return time.Unix(end+1, 0) }
	if err := e.SyncBuildRemaining(r); err != nil || Get(r, Key(3096, 7)) != 0 {
		t.Fatal("expired bonus remained active", err)
	}
}

func TestBuildRemainingPowerPlantUnlockAndLevel(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(5001, 2000)
	r.Set(Key(14020, 6), 1)
	if err := e.UnlockBuild(r, 609); !IsRefusal(err) {
		t.Fatal("plant technology condition bypassed", err)
	}
	r.Set(Key(1012, 1131), 1)
	if err := e.UnlockBuild(r, 609); err != nil || Get(r, Key(2020, 609)) != 1 {
		t.Fatal("plant unlock", err)
	}
	value, err := e.Value(r, []any{int64(225), []any{int64(1)}})
	if err != nil || value != 1 {
		t.Fatal("electricity level condition", value, err)
	}
	for i, raw := range e.Config.Get("Build", 609).A("lv_cost") {
		item := gameconfig.Number(raw)
		r.Set(Key(13005, item), gameconfig.Number(e.BuildLevel(609, 1).A("cost")[i]))
	}
	if err := e.LevelBuild(r, 609); err != nil || Get(r, Key(2020, 609)) != 2 {
		t.Fatal("plant level", err)
	}
	capacity, err := e.buildElectricalCapacity(r)
	if err != nil || capacity != 1130 {
		t.Fatal("upgraded plant capacity", capacity, err)
	}
}

func TestBuildRemainingConcurrentFileStoreLevelLimit(t *testing.T) {
	e := buildRemainingEngine(t)
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := func() *storage.Role { r := buildRemainingRole(); r.Set(5001, 2); return r }
	if _, err := s.LoadOrCreate("file-race", initial); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Transaction("file-race", initial, func(r *storage.Role) error {
				_, err := e.BuildOneKey(r, 301, 1, 0, false)
				return err
			})
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	passed := 0
	for err := range results {
		if err == nil {
			passed++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if passed != 1 {
		t.Fatalf("level limit accepted %d times", passed)
	}
	opened, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	r, err := opened.LoadOrCreate("file-race", nil)
	if err != nil || Get(r, Key(2020, 301)) != 2 || Get(r, Key(13005, 110005)) != 9960 {
		t.Fatal("concurrent level cost or reopen mismatch", err)
	}
}

func TestBuildRemainingMySQLConcurrentBatchAndClaims(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	e := buildRemainingEngine(t)
	a, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	account := fmt.Sprintf("build-remaining-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := buildRemainingRole()
		r.Account = account
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Set(5001, 2)
		return r
	}
	if _, err := a.LoadOrCreate(account, initial); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Transaction(account, initial, func(r *storage.Role) error { _, err := e.BuildOneKey(r, 301, 1, 0, false); return err })
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success, refusal := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			refusal++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || refusal != 1 {
		t.Fatalf("level race %d/%d", success, refusal)
	}
	r, err := b.LoadOrCreate(account, initial)
	if err != nil || Get(r, Key(2020, 301)) != 2 || Get(r, Key(13005, 110005)) != 9960 {
		t.Fatal("cross-handle state", err)
	}
	before, _ := json.Marshal(r)
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(5001, 10)
		if _, err := e.BuildOneKey(r, 301, 1, 0, false); err != nil {
			return err
		}
		return errors.New("injected build failure before commit")
	}); err == nil {
		t.Fatal("injected SQL rollback failure missing")
	}
	r, err = b.LoadOrCreate(account, initial)
	after, _ := json.Marshal(r)
	if err != nil || string(before) != string(after) {
		t.Fatal("SQL aborted building transaction leaked", err)
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(2004, 6128), 1)
		r.Set(Key(13005, 100000), 350000)
		r.Set(5002, 300000)
		return e.TriggerBuildHomeless(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error { r.Set(5002, 340000); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range []*storage.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Transaction(account, initial, e.ClaimBuildHomeless)
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r, err = c.LoadOrCreate(account, initial)
	if err != nil || Get(r, Key(1096, 7)) != e.Sec()+3600 || Get(r, 18002) != 40000 {
		t.Fatal("concurrent claim or reopen", err)
	}
}

func TestPeopleValueCountIsHousedPopulation(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(Key(13005, 100000), 620)
	r.Set(5002, 800)
	if err := e.SyncBuildRemaining(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3002) != 620 || Get(r, 1002) != 0 {
		t.Fatal("housed people", Get(r, 3002), Get(r, 1002))
	}
	r.Set(Key(13005, 100000), 1000)
	if err := e.SyncBuildRemaining(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 3002) != 800 || Get(r, 1002) != 200 {
		t.Fatal("over capacity", Get(r, 3002), Get(r, 1002))
	}
}
