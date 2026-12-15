package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampPeakMapRecordConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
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
	acc := fmt.Sprintf("six-camp-peak-entry-%d", time.Now().UnixNano())
	world := acc + "-world"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		r.Set(Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(Key(13005, 110193), 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampPeakMapCommand(rs[world], r, nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, op string, args gameconfig.Row, abort bool) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			fingerprint := func() string {
				v := map[string]any{}
				for k, value := range rs[acc].Attributes {
					n, _ := strconv.ParseInt(k, 10, 64)
					if n%1000 == 147 {
						v[k] = value
					}
				}
				for _, r := range []*storage.Role{rs[acc], rs[world]} {
					for k, value := range r.Data {
						if strings.HasPrefix(k, "six-camp:") {
							v[r.Account+":"+k] = value
						}
					}
				}
				raw, _ := json.Marshal(v)
				return string(raw)
			}
			before := fingerprint()
			_, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, op, args)
			if before != fingerprint() {
				return errors.New("peak mutated normal military state")
			}
			if er == nil && abort {
				return errors.New("abort")
			}
			return er
		})
		return er
	}

	args := gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}
	run := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			out, er := e.SixCampPeakRecordData(rs[world], rs[acc], args)
			if er != nil {
				return er
			}
			if len(out.(map[string]any)["list"].([]SixCampMapRecord)) != 1 {
				return errors.New("duplicate baseline")
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return er
	}
	if er := run(a, true); er == nil {
		t.Fatal("rollback missing")
	}
	shared, _ := b.LoadOrCreate(world, makers[world])
	v, _ := e.sixCampPeakMap(shared)
	if len(v.MapRecords) != 0 {
		t.Fatal("rollback leaked")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := run(st, false); er != nil {
				t.Error(er)
			} else {
				wins.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 12 {
		t.Fatal("reads", wins.Load())
	}
	c := open()
	defer c.Close()
	if er := run(c, false); er != nil {
		t.Fatal("reopen", er)
	}
	// Bounded independent full snapshots, no historical conquest is fabricated.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		for i := int64(0); i < 70; i++ {
			if er = e.sixCampPeakRecordSnapshot(v, m, e.sixCampNowMS()+i); er != nil {
				return er
			}
		}
		return writePrivate(rs[world], "six-camp-peak:map", v)
	})
	if err != nil {
		t.Fatal(err)
	}
	shared, _ = c.LoadOrCreate(world, makers[world])
	v, _ = e.sixCampPeakMap(shared)
	if len(v.MapRecords) != 64 || len(v.MapRecords[0].InfoL) == 0 || len(v.MapRecords[0].InfoL) != len(v.MapRecords[63].InfoL) {
		t.Fatal("bounded full snapshot missing")
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakRecordData(rs[world], rs[acc], gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 2})
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("wrong group", err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := run(c, false); !IsRefusal(er) {
		t.Fatal("stale period", er)
	}
	_ = call
}
