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

func TestSixCampPeakBackHomeConcurrentReopen(t *testing.T) {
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

	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "syncPower", gameconfig.Row{"activityId": 815})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakBackHome(rs[world], rs[acc], gameconfig.Row{"activityId": 815})
			if er == nil && abort {
				return errors.New("rollback")
			}
			return er
		})
		return er
	}
	if er := run(a, false); !IsRefusal(er) {
		t.Fatal("non unified accepted", er)
	}
	// Explicit final-city ownership fixture; no fabricated victory is created by the operation.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		v, er := e.sixCampPeakMap(rs[world])
		if er != nil {
			return er
		}
		for _, row := range cfg.Tables["SixCampTile"] {
			if row.N("mapType") == 2 && row.N("city") > 0 {
				id, er := e.sixCampPeakCanonicalTile(row.N("tid"))
				if er != nil {
					return er
				}
				v.Tiles[id] = &SixCampTileState{Tile: id, Camp: m.Camp}
			}
		}
		m.Troops[1].Count = 25
		m.Troops[1].AutoSummon = false
		m.Troops[1].AutoMove = false
		if er = writePrivate(rs[world], "six-camp-peak:map", v); er != nil {
			return er
		}
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := run(a, true); er == nil {
		t.Fatal("no rollback")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	m, _ := e.sixCampPeakMilitary(r)
	if m.Troops[1].Count != 25 || Get(r, Key(13005, 139002)) != 0 {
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
			er := run(st, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate awards", wins.Load())
	}
	c := open()
	defer c.Close()
	r, _ = c.LoadOrCreate(acc, makers[acc])
	m, _ = e.sixCampPeakMilitary(r)
	if m.Troops[1].Count != 0 || m.Merit != 0 || Get(r, Key(13005, 139002)) != 25 || Get(r, Key(19147, 1)) != 777 {
		t.Fatal("reopen mismatch", m)
	}
	if er := run(c, false); !IsRefusal(er) {
		t.Fatal("empty army accepted", er)
	}
	// Original modal sends a zero-add summon when an actual home army is already full.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		m.Troops[1].Count = m.Troops[1].Max
		if er = writePrivate(rs[acc], "six-camp-peak:military", m); er != nil {
			return er
		}
		_, er = e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "summon", gameconfig.Row{"activityId": 815, "summonList": []any{map[string]any{"soldierType": int64(1), "count": int64(0)}}})
		return er
	})
	if err != nil {
		t.Fatal("validated no-add confirmation", err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		m, er := e.sixCampPeakMilitary(rs[acc])
		if er != nil {
			return er
		}
		m.Troops[1].Moving = true
		return writePrivate(rs[acc], "six-camp-peak:military", m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if er := run(c, false); !IsRefusal(er) {
		t.Fatal("moving army accepted", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := run(c, false); !IsRefusal(er) {
		t.Fatal("old period accepted", er)
	}
	_ = call
}
