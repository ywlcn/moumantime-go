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

func TestSixCampPeakTerritoryConcurrentReopen(t *testing.T) {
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
	member := acc + "-member"
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return &storage.Role{Account: acc, ID: 2001, Attributes: map[string]any{}} }, world: func() *storage.Role { return &storage.Role{Account: world, ID: 2002, Attributes: map[string]any{}} }}
	makers[member] = func() *storage.Role { return &storage.Role{Account: member, ID: 2003, Attributes: map[string]any{}} }
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(Key(2004, 1034), true)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 10000)
		r.Set(5001, 1)
		r.Set(Key(19147, 1), 777)
		r.Set(21147, 888)
		r.Set(Key(13005, 110193), 1)
		if er := writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{3001: {ID: 3001, Leader: 2001, Members: map[int64]UnionMember{2001: {ID: 2001, Account: acc}, 2003: {ID: 2003, Account: member}}}}}); er != nil {
			return er
		}
		_, er := e.SixCampPeakMapCommand(rs[world], r, nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		if er != nil {
			return er
		}
		rs[member].Set(Key(2004, 1034), true)
		_, er = e.SixCampPeakMapCommand(rs[world], rs[member], nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}

	query := func(st *storage.Store, uid int64) ([]int64, error) {
		var ids []int64
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			v, er := e.SixCampPeakUnionTile(rs[world], rs[acc], gameconfig.Row{"activityId": 815, "unionId": uid})
			if er == nil {
				ids = v.(map[string]any)["tileIds"].([]int64)
			}
			return er
		})
		return ids, er
	}
	ids, err := query(a, 3001)
	if err != nil || len(ids) == 0 {
		t.Fatal(ids, err)
	}
	home := ids[0]
	if _, er := query(a, 9999); !IsRefusal(er) {
		t.Fatal("unknown guild accepted", er)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			list, er := query(st, 3001)
			if er == nil && (len(list) != len(ids) || list[0] != home) {
				er = fmt.Errorf("unstable territory")
			}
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
	change := func(abort bool) error {
		_, er := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			v, er := e.sixCampPeakMap(rs[world])
			if er != nil {
				return er
			}
			v.Tiles[home] = &SixCampTileState{Tile: home, Camp: 0}
			if er = writePrivate(rs[world], "six-camp-peak:map", v); er != nil {
				return er
			}
			if abort {
				return errors.New("rollback capture fixture")
			}
			return nil
		})
		return er
	}
	if change(true) == nil {
		t.Fatal("rollback absent")
	}
	after, err := query(a, 3001)
	if err != nil || len(after) != len(ids) {
		t.Fatal("rollback lost territory", err)
	}
	if err = change(false); err != nil {
		t.Fatal(err)
	}
	after, err = query(a, 3001)
	if err != nil || len(after) != len(ids)-1 {
		t.Fatal("authoritative ownership not applied", after, err)
	}
	c := open()
	defer c.Close()
	after, err = query(c, 3001)
	if err != nil || len(after) != len(ids)-1 {
		t.Fatal("reopen lost capture", after, err)
	}
	r, err := c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(19147, 1)) != 777 || Get(r, 21147) != 888 {
		t.Fatal("812 mutated", err)
	}
}
