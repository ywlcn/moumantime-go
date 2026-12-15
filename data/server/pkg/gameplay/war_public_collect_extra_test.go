package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync/atomic"
	"testing"
	"time"
)

func TestWarPublicCollectExtraRepeatedDefenderWins(t *testing.T) {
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
	prefix := fmt.Sprintf("public-extra-%d", time.Now().UnixNano())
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
			r.Set(Key(90041, 1), int64(1000-i*900))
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

	travel := int64(len(path)) * cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")
	if err = dispatch(a, p1); err != nil {
		t.Fatal(err)
	}
	clock.Add(travel)
	if err = run(a, p1, func(rs map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 5; attempt++ {
		if err = dispatch(b, p2); err != nil {
			t.Fatal(err)
		}
		clock.Add(travel)
		if attempt == 4 {
			injected := errors.New("rollback fifth victory")
			if er := run(a, p1, func(rs map[string]*storage.Role) error { return injected }); !errors.Is(er, injected) {
				t.Fatal(er)
			}
			r, er := b.LoadOrCreate(p1, makers[p1])
			if er != nil {
				t.Fatal(er)
			}
			streak, er := warReadKillStreak(world, r)
			if er != nil || streak.Count != 4 {
				t.Fatal("rollback leaked fifth victory", streak, er)
			}
			w, er := b.LoadOrCreate(world, makers[world])
			if er != nil {
				t.Fatal(er)
			}
			cursor, er := WarKillCursor(w)
			if er != nil || cursor != 0 {
				t.Fatal("rollback leaked milestone", cursor, er)
			}
		}
		if err = run(a, p1, func(rs map[string]*storage.Role) error {
			w, _ := readWarPublic(rs[world])
			n := w.Nodes[node]
			def := w.Armies[warPublicKey(rs[p1], 1)]
			if n.RoleID != rs[p1].ID || def.State != 9 {
				return errors.New("strong defender lost collection")
			}
			if def.Collected+n.Left != total {
				return fmt.Errorf("partial conservation: collected=%d left=%d total=%d", def.Collected, n.Left, total)
			}
			if Get(rs[p1], Key(13005, res)) != 0 {
				return errors.New("defending prematurely granted assets")
			}
			if len(w.Notices[p1]) != attempt+1 || len(w.Notices[p2]) != attempt+1 {
				return errors.New("missing repeated battle notices")
			}
			streak, er := warReadKillStreak(world, rs[p1])
			if er != nil || streak.Count != int64(attempt+1) {
				return fmt.Errorf("defender streak: %+v %v", streak, er)
			}
			events, er := WarKillEventsAfter(rs[world], 0)
			if er != nil || len(events) != (attempt+1)/5 {
				return fmt.Errorf("defender milestone notices: %+v %v", events, er)
			}
			if len(events) > 0 && (events[0].Notice.PlayerID != rs[p1].ID || events[0].Notice.Count != 5 || events[0].Notice.ShutDown) {
				return errors.New("wrong defender milestone payload")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		clock.Add(travel)
		if err = run(b, p2, func(rs map[string]*storage.Role) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	reopened := open()
	defer reopened.Close()
	if err = run(reopened, p1, func(rs map[string]*storage.Role) error {
		streak, er := warReadKillStreak(world, rs[p1])
		if er != nil || streak.Count != 5 {
			return fmt.Errorf("reopen lost streak: %+v %v", streak, er)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = run(a, p1, func(rs map[string]*storage.Role) error {
		_, er := e.WarPublicCollectRecall(rs[world], rs[p1], rs, 1)
		return er
	}); err != nil {
		t.Fatal(err)
	}
	if err = run(b, p1, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if Get(rs[p1], Key(13005, res))+Get(rs[p2], Key(13005, res))+w.Nodes[node].Left != total {
			return errors.New("repeat defense final conservation")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWarPublicCollectExtraGuildAndRoundCancellation(t *testing.T) {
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
	prefix := fmt.Sprintf("public-extra-%d", time.Now().UnixNano())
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
			r.Set(Key(90041, 1), int64(1000-i*900))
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

	travel := int64(len(path)) * cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")
	if err = dispatch(a, p1); err != nil {
		t.Fatal(err)
	}
	clock.Add(travel + 3)
	if err = run(a, p1, func(rs map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var priorLeft, priorCount, priorAssets int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		priorLeft = w.Nodes[node].Left
		if priorLeft > total || priorLeft < 0 {
			return errors.New("invalid pre-cancellation resource pool")
		}
		priorCount = Get(rs[p1], Key(90041, 1))
		priorAssets = Get(rs[p1], Key(13005, res))
		rs[p1].Set(1052, 3)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = run(b, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if w.Armies[warPublicKey(rs[p1], 1)].State != 0 || w.Nodes[node].RoleID != 0 || w.Nodes[node].Army != "" {
			return errors.New("guild change did not cancel army")
		}
		if w.Nodes[node].Left != priorLeft || Get(rs[p1], Key(90041, 1)) != priorCount || Get(rs[p1], Key(13005, res)) != priorAssets {
			return errors.New("guild cancellation changed resources/soldiers/assets")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = dispatch(a, p2); err != nil {
		t.Fatal(err)
	}
	clock.Add(travel + 3)
	if err = run(a, p2, func(rs map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var newRound int64
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		newRound = Get(rs[p2], 63041) + 1
		for _, acc := range []string{p1, p2} {
			rs[acc].Set(63041, newRound)
			rs[acc].Set(36041, e.Sec()-86400)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = run(b, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if w.Round != newRound || len(w.Armies) != 0 || w.Nodes[node] != nil {
			return errors.New("round cancellation kept old army/node")
		}
		if Get(rs[p2], Key(89041, 1)) != 0 || Get(rs[p2], Key(13005, res)) != 0 {
			return errors.New("round cancellation granted old pending reward")
		}
		for _, n := range w.Nodes {
			if n.Left != n.Total || n.RoleID != 0 {
				return errors.New("new round node not pristine")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	if err = run(c, p2, func(rs map[string]*storage.Role) error {
		w, _ := readWarPublic(rs[world])
		if len(w.Armies) != 0 || w.Round != newRound {
			return errors.New("reopen restored canceled armies")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
