package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestJoyLifeCivilCounterDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			st, er = storage.OpenConfig(config)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	account := fmt.Sprintf("joy-civil-counter-%d", time.Now().UnixNano())
	init := func() *storage.Role {
		r := &storage.Role{ID: time.Now().UnixMilli(), Account: account, Attributes: map[string]any{"1061": int64(1)}}
		r.Set(Key(2004, 5150), true)
		return r
	}
	_, err = a.Transaction(account, init, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	abort := errors.New("abort count")
	_, err = a.Transaction(account, init, func(r *storage.Role) error {
		if _, er := e.JoyLifeCivilizationEnergyUse(r, 816, 1); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	read := func(st *storage.Store) *storage.Role {
		r, er := st.LoadOrCreate(account, init)
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	v, _ := e.JoyLifeEnergyUsed(read(a))
	if v != 0 || Get(read(a), Key(13005, 173112)) != 30 {
		t.Fatal("rollback count or debit leaked")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 && os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
				st = b
			}
			_, er := st.Transaction(account, init, func(r *storage.Role) error { _, er := e.JoyLifeCivilizationEnergyUse(r, 816, 1); return er })
			errs <- er
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	r := read(a)
	v, _ = e.JoyLifeEnergyUsed(r)
	if v != 12 || Get(r, Key(13005, 173112)) != 18 || Get(r, 19180) != 0 {
		t.Fatal("wrong authoritative count or premature dt projection", v)
	}
	if !IsRefusal(e.JoyLifeUISetting(r, 19180, 13)) {
		t.Fatal("forged consumption accepted")
	}
	if err = e.JoyLifeUISetting(r, 19180, 4); err != nil || Get(r, 19180) != 12 {
		t.Fatal("stale acknowledgement not reconciled", err)
	}
	if count, er := e.Value(r, []any{int64(1004), []any{}}); er != nil || count != 12 {
		t.Fatal("condition 1004 not authoritative", count, er)
	}
	_, err = a.Transaction(account, init, func(r *storage.Role) error {
		_, er := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 816)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	reopen := open()
	defer reopen.Close()
	if Get(read(reopen), 19180) != 12 {
		t.Fatal("bootstrap did not recover missed acknowledgement")
	}

	r = read(reopen)
	r.Set(16180, 814)
	if n, _ := e.JoyLifeEnergyUsed(r); n != 0 {
		t.Fatal("civil leaked to814", n)
	}
	r.Set(16180, 816)
	if _, er := e.JoyLifeCivilizationEquipmentCommand(r, "tripodDraw", 816, 0); er != nil {
		t.Fatal(er)
	}
	if n, _ := e.JoyLifeDrawCount(r); n != 1 {
		t.Fatal("civil draw count", n)
	}
	if er := e.JoyLifeUISetting(r, 7180, 1); er != nil {
		t.Fatal(er)
	}
	p, _ := readPrivate[*JoyLifeCivilization](r, joyCivilKey(816))
	if _, er := e.JoyLifeCivilizationEquipmentCommand(r, "equipmentReplace", 816, p.Forge.Pending.EquipmentID); er != nil {
		t.Fatal(er)
	}
	if n, _ := e.JoyLifeHasEquipment(r); n != 1 {
		t.Fatal("civil worn", n)
	}
	if er := e.JoyLifeUISetting(r, 20180, 1); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	for _, fn := range []func(*storage.Role) (int64, error){e.JoyLifeEnergyUsed, e.JoyLifeDrawCount, e.JoyLifeHasEquipment} {
		if n, er := fn(r); er != nil || n != 0 {
			t.Fatal("old period", n, er)
		}
	}
}
