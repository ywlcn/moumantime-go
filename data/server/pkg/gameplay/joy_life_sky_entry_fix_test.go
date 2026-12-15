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

func TestJoyLifeSkyEntryFixDurable(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	account := fmt.Sprintf("sky-entry-%d", time.Now().UnixNano())
	maker := func() *storage.Role {
		r := &storage.Role{ID: 10001, Account: account, Attributes: map[string]any{}}
		r.Set(1061, 71)
		r.Set(Key(2004, 5150), true)
		return r
	}
	txn := func(s *storage.Store, enter, abort bool) error {
		_, er := s.Transaction(account, maker, func(r *storage.Role) error {
			var x error
			if enter {
				_, x = e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", 817)
			} else {
				x = e.JoyLifeSkyRepairRecoverItem(r)
			}
			if x == nil && abort {
				return errors.New("forced rollback")
			}
			return x
		})
		return er
	}
	if txn(a, false, true) == nil {
		t.Fatal("abort")
	}
	r, _ := b.LoadOrCreate(account, maker)
	if Get(r, Key(4005, 177109)) != 0 {
		t.Fatal("anchor rollback")
	}
	parallel := func(enter bool) {
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				if er := txn(s, enter, false); er != nil {
					t.Error(er)
				}
			}(i)
		}
		wg.Wait()
	}
	parallel(false)
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(account, maker)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := readPrivate[*JoyLifeCivilization](r, joyCivilKey(817))
	v, _ := readPrivate[*JoyLifeEnergy](r, joyCivilEnergyKey(817))
	if p != nil || v != nil || Get(r, Key(13005, 177109)) != 0 || Get(r, Key(2005, 177109)) != 0 || Get(r, 16180) != 0 || Get(r, Key(4005, 177109)) != e.Sec() {
		t.Fatal("pre-entry poll created participation or assets")
	}
	now = now.Add(2 * time.Hour)
	if err = txn(b, false, false); err != nil {
		t.Fatal(err)
	}
	if txn(a, true, true) == nil {
		t.Fatal("enter rollback")
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 177109)) != 0 {
		t.Fatal("rolled back entry grant")
	}
	parallel(true)
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 177109)) != 30 || Get(r, Key(2005, 177109)) != 30 {
		t.Fatal("initial energy not exactly30")
	}
	if _, err = a.Transaction(account, maker, func(r *storage.Role) error { _, er := e.JoyLifeCivilizationEnergyUse(r, 817, 1); return er }); err != nil {
		t.Fatal(err)
	}
	now = now.Add(900 * time.Second)
	parallel(false)
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(13005, 177109)) != 30 || Get(r, Key(2005, 177109)) != 31 {
		t.Fatal("post-entry concurrent recovery")
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	if err = txn(a, false, false); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(2005, 177109)) != 31 {
		t.Fatal("display grant")
	}
	now = now.Add(24 * time.Hour)
	if err = txn(a, false, false); err != nil {
		t.Fatal(err)
	}
	r, _ = c.LoadOrCreate(account, maker)
	if Get(r, Key(2005, 177109)) != 31 {
		t.Fatal("new week auto grant")
	}
	world := account + "-world"
	makers := map[string]func() *storage.Role{account: maker, world: func() *storage.Role { return &storage.Role{ID: 9000001, Account: world, Attributes: map[string]any{}} }}
	start, _, _ := e.activityPeriod()
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w := rs[world]
		for _, x := range []struct{ server, id, member int64 }{{71, 817, 101}, {71, 816, 102}, {72, 817, 103}} {
			if er := writePrivate(w, joyCivilMountKey(x.server, x.id), &JoyLifeMountWorld{Period: start, Members: map[int64]*JoyLifeMountMember{x.member: {ID: x.member, Sect: 301}}}); er != nil {
				return er
			}
		}
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for _, id := range []int64{101, 102, 103} {
			u.Guilds[id] = &UnionData{ID: id, Name: fmt.Sprint(id), Members: map[int64]UnionMember{id: {ID: id, Job: 2}}}
		}
		return writePrivate(w, "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = b.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		data, er := e.JoyLifeSkyActivityGroup(rs[world], rs[account])
		if er != nil {
			return er
		}
		v := data.(map[string]any)
		if v["serverList"].([]int64)[0] != 71 || len(v["unionInfoList"].([]any)) != 1 || v["unionInfoList"].([]any)[0].(map[string]any)["unionId"] != int64(101) {
			return errors.New("group activity/server isolation")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wr, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	data, err := e.JoyLifeSkyActivityGroup(wr, r)
	if err != nil || len(data.(map[string]any)["unionInfoList"].([]any)) != 0 {
		t.Fatal("old period members", err)
	}
}
