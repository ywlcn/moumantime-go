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

func TestSongAutoConfigRealPermissionRoutesQuotaWeightAndAtomicReplacement(t *testing.T) {
	e := ployTestEngine(t)
	r := songMarketRole(t, e, "song-auto-config")
	call := func(op string, cities []int64, data []SongAutoCity) error {
		return e.SongAutoConfig(r, op, 1, cities, data)
	}
	if err := call("setAutoCityLine", []int64{19, 21}, nil); !IsRefusal(err) {
		t.Fatal("inactive privilege accepted", err)
	}
	r.Set(Key(1096, 5), e.Sec()+600)
	if err := call("setAutoCityLine", []int64{19, 21}, nil); err != nil {
		t.Fatal(err)
	}
	if err := call("setAutoBuyGoods", nil, []SongAutoCity{{19, []int64{66}, []int64{10}}}); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(r)
	for _, data := range [][]SongAutoCity{{{19, []int64{75}, []int64{1}}}, {{19, []int64{66, 66}, []int64{1, 1}}}, {{19, []int64{66}, []int64{34}}}, {{19, []int64{66}, []int64{-1}}}} {
		if err := call("setAutoBuyGoods", nil, data); !IsRefusal(err) {
			t.Fatal("invalid purchase accepted", data, err)
		}
	}
	for _, cities := range [][]int64{{19, 19}, {19, 20}, {19, 999}} {
		if err := call("setAutoCityLine", cities, nil); !IsRefusal(err) {
			t.Fatal("invalid route accepted", cities, err)
		}
	}
	if err := call("setAutoBuyCityAndGoods", nil, []SongAutoCity{{19, []int64{66}, []int64{1}}, {21, []int64{66}, []int64{1}}}); !IsRefusal(err) {
		t.Fatal("partial invalid import accepted", err)
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("invalid route/stock/import changed state")
	}
	if err := call("setAutoBuyCityAndGoods", nil, []SongAutoCity{{21, []int64{75}, []int64{2}}, {19, []int64{66}, []int64{3}}}); err != nil {
		t.Fatal(err)
	}
	cities, err := songAutoCities(r, 1)
	if err != nil || len(cities) != 2 || cities[0] != 21 || cities[1] != 19 || Get(r, Key(76164, 10066)) != 3 || Get(r, Key(76164, 10075)) != 2 {
		t.Fatal("import failed", cities, err)
	}
	if err := call("setAutoBuyGoods", nil, []SongAutoCity{{19, []int64{66}, []int64{0}}}); err != nil {
		t.Fatal(err)
	}
	if err := call("setAutoCityLine", []int64{19}, nil); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(76164, 10075)) != 0 {
		t.Fatal("removed city's purchases persisted")
	}
	r.Set(54164, 1)
	if err := call("setAutoCityLine", nil, nil); !IsRefusal(err) {
		t.Fatal("editing running route accepted", err)
	}
	r.Set(54164, 0)
	r.Set(Key(1096, 5), e.Sec())
	if err := call("setAutoCityLine", nil, nil); !IsRefusal(err) {
		t.Fatal("expired privilege accepted", err)
	}
	r.Set(Key(2096, 5), true)
	if err := call("setAutoCityLine", nil, nil); err != nil {
		t.Fatal(err)
	}
	if c, err := songAutoCities(r, 1); err != nil || len(c) != 0 {
		t.Fatal("empty route not stored", c, err)
	}
}

func TestSongAutoConfigConcurrentWholeImportsRollbackAndReopen(t *testing.T) {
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
	account := fmt.Sprintf("song-route-%d", time.Now().UnixNano())
	initial := func() *storage.Role { r := songMarketRole(t, e, account); r.Set(Key(2096, 5), true); return r }
	saved, err := a.Transaction(account, initial, func(*storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(saved)
	money := Get(saved, Key(13005, 154002))
	injected := errors.New("after route save failure")
	plans := [][]SongAutoCity{{{19, []int64{66}, []int64{10}}, {21, []int64{75}, []int64{2}}}, {{21, []int64{75}, []int64{4}}, {19, []int64{66}, []int64{5}}}}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		if err := e.SongAutoConfig(r, "setAutoBuyCityAndGoods", 1, nil, plans[0]); err != nil {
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
		t.Fatal("route rollback failed")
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
			_, err := s.Transaction(account, initial, func(r *storage.Role) error { return e.SongAutoConfig(r, "setAutoBuyCityAndGoods", 1, nil, plans[i%2]) })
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
	opened := open()
	defer opened.Close()
	saved, err = opened.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	cities, err := songAutoCities(saved, 1)
	if err != nil || len(cities) != 2 {
		t.Fatal(cities, err)
	}
	x, y := Get(saved, Key(76164, 10066)), Get(saved, Key(76164, 10075))
	if !(cities[0] == 19 && x == 10 && y == 2 || cities[0] == 21 && x == 5 && y == 4) {
		t.Fatal("mixed concurrent plan", cities, x, y)
	}
	if Get(saved, Key(13005, 154002)) != money || Get(saved, Key(13005, 154034)) != 0 {
		t.Fatal("saving configuration purchased goods")
	}
}
