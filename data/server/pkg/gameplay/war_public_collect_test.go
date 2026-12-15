package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarPublicCollectRealContestedConservationRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC).Unix())
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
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
	prefix := fmt.Sprintf("public-resource-%d", time.Now().UnixNano())
	world, p1, p2 := prefix+"-w", prefix+"-1", prefix+"-2"
	makers := map[string]func() *storage.Role{}
	for i, acc := range []string{world, p1, p2} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{Account: acc, ID: time.Now().UnixNano()%1000000000000 + int64(i), Attributes: map[string]any{}}
		}
	}
	run := func(s *storage.Store, actor string, fn func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if er := e.WarPublicCollectSync(rs[world], rs[actor], rs); er != nil {
				return er
			}
			return fn(rs)
		})
		return er
	}
	var node, city, res, total, home int64
	path := []any{}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i, acc := range []string{p1, p2} {
			r := rs[acc]
			r.Set(1052, int64(i+1))
			r.Set(3061, e.Sec()-8*86400)
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2004, 2013), true)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(90041, 1), int64(1000+i*9000))
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		if er := e.WarPublicCollectSync(rs[world], rs[p1], rs); er != nil {
			return er
		}
		nodes := WarPublicCollectView(rs[world], rs[p1])
		if len(nodes) == 0 {
			return errors.New("no real nodes")
		}
		n := nodes[0]
		node, city, res, total = n.ID, n.City, n.Resource, n.Total
		home = Get(rs[p1], 21041)
		paths := map[int64][]int64{home: {home}}
		queue := []int64{home}
		for len(queue) > 0 {
			at := queue[0]
			queue = queue[1:]
			if at == city {
				break
			}
			for _, raw := range cfg.Get("WarCity", at).A("near") {
				id := gameconfig.Number(raw)
				if paths[id] == nil {
					paths[id] = append(append([]int64{}, paths[at]...), id)
					queue = append(queue, id)
				}
			}
		}
		for _, id := range paths[city] {
			path = append(path, id)
		}
		if len(path) == 0 {
			return errors.New("node unreachable")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dispatch := func(s *storage.Store, acc string) error {
		return run(s, acc, func(rs map[string]*storage.Role) error {
			_, er := e.WarPublicCollectDispatch(rs[world], rs[acc], rs, gameconfig.Row{"id": node, "cityTid": city, "soldierType": int64(1), "pathList": path})
			return er
		})
	}
	if err = dispatch(a, p1); err != nil {
		t.Fatal(err)
	}
	travel := int64(len(path)) * cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")
	clock.Add(travel + 10)
	if err = dispatch(b, p2); err != nil {
		t.Fatal(err)
	}
	clock.Add(travel)
	var firstAward int64
	if err = run(a, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		n := w.Nodes[node]
		if n.RoleID != rs[p2].ID {
			return fmt.Errorf("real stronger attacker did not take resource: %+v", n)
		}
		firstAward = Get(rs[p1], Key(13005, res))
		if firstAward <= 0 || firstAward+n.Left != total {
			return fmt.Errorf("interrupted collection conservation %d + %d != %d", firstAward, n.Left, total)
		}
		if Get(rs[p1], Key(90041, 1)) != 900 || Get(rs[p2], Key(90041, 1)) != 9900 {
			return errors.New("actual casualties missing")
		}
		if len(w.Notices[p1]) != 1 || len(w.Notices[p2]) != 1 {
			return errors.New("battle notices missing")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	clock.Add(10)
	rollback := errors.New("forced collect rollback")
	if er := run(a, p2, func(rs map[string]*storage.Role) error {
		if _, er := e.WarPublicCollectRecall(rs[world], rs[p2], rs, 1); er != nil {
			return er
		}
		return rollback
	}); !errors.Is(er, rollback) {
		t.Fatal(er)
	}
	if err = run(b, p2, func(rs map[string]*storage.Role) error {
		if Get(rs[p2], Key(13005, res)) != 0 {
			return errors.New("rollback leaked award")
		}
		_, er := e.WarPublicCollectRecall(rs[world], rs[p2], rs, 1)
		return er
	}); err != nil {
		t.Fatal(err)
	}
	clock.Add(travel + 1)
	if err = run(a, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if firstAward+Get(rs[p2], Key(13005, res))+w.Nodes[node].Left != total {
			return errors.New("partial recall violated conservation")
		}
		if Get(rs[p2], Key(89041, 1)) != 0 {
			return errors.New("not home")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := dispatch(s, p2); er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("concurrent dispatch", wins.Load())
	}
	c := open()
	defer c.Close()
	if err = dispatch(c, p2); !IsRefusal(err) {
		t.Fatal("reopen lost busy", err)
	}
	// Far-future settlement is finite and never creates resources beyond the node.
	clock.Add(86400)
	if err = run(c, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if firstAward+Get(rs[p2], Key(13005, res))+w.Nodes[node].Left != total {
			return errors.New("offline conservation")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWarPublicCollectOwnedInventSpeed(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 10000000001, Account: "public-speed-owned-fixture", Attributes: map[string]any{}}
	r.Set(Key(2004, 6400), true)
	r.Set(Key(8333, 1), true)
	r.Set(Key(7333, 101), 123)
	if err = writePrivate(r, InventRecordsKey, map[int64]InventPublic{123: {ID: 123, Tid: 1, State: 2, TypeTid: 1, SlotTid: 1, PropList: []InventProp{{Prop: 60285, Value: 50}}}}); err != nil {
		t.Fatal(err)
	}
	bonus, err := e.warPublicCollectBonus(r)
	if err != nil || bonus != 50 {
		t.Fatal("owned 9201/128 speed source", bonus, err)
	}
	r.Set(Key(7333, 101), 0)
	bonus, err = e.warPublicCollectBonus(r)
	if err != nil || bonus != 0 {
		t.Fatal("unequipped speed source", bonus, err)
	}
}
