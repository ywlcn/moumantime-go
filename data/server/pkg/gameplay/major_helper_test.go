package gameplay

import (
	"encoding/json"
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

func TestMajorHelperActualBattleConcurrentRewardRollbackReopen(t *testing.T) {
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
	prefix := fmt.Sprintf("major-helper-%d", time.Now().UnixNano())
	public, major := prefix+"-public", prefix+"-major"
	members := []string{}
	makers := map[string]func() *storage.Role{}
	seedID := time.Now().UnixNano() % 1000000000000
	serverID := seedID%1000000000 + 1
	for i := int64(0); i < max(int64(10), cfg.Constants.N("WAR_UNION_MEM")*2); i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		members = append(members, acc)
		makers[acc] = func() *storage.Role { return &storage.Role{ID: seedID + i, Account: acc, Attributes: map[string]any{}} }
	}
	for i, acc := range []string{public, major} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: seedID + 1000 + int64(i), Account: acc, Attributes: map[string]any{}}
		}
	}
	master, victim, enemy := members[0], members[2], members[1]
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(s *storage.Store, fn func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, fn)
		return er
	}
	var node, city, resource, total int64
	path := []any{}
	must(run(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Name: "helper guild", Level: cfg.Constants.N("WAR_UNION_LV"), Members: map[int64]UnionMember{}}, 2: {ID: 2, Name: "enemy guild", Level: cfg.Constants.N("WAR_UNION_LV"), Members: map[int64]UnionMember{}}}}
		byID := map[int64]*storage.Role{}
		for i, acc := range members {
			r := rs[acc]
			byID[r.ID] = r
			gid := int64(i%2 + 1)
			u.Guilds[gid].Members[r.ID] = UnionMember{ID: r.ID, Account: acc, Joined: e.Sec()}
			r.Set(1052, gid)
			r.Set(1061, serverID)
			r.Set(3061, e.Sec()-8*86400)
			for _, id := range []int64{5006, 2013, 5888} {
				r.Set(Key(2004, id), 1)
			}
			r.Set(Key(2021, 1), 101)
			r.Set(Key(90041, 1), 1000)
			r.Set(24001, 100000)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		rs[master].Set(Key(90041, 1), 50000)
		rs[enemy].Set(Key(90041, 1), 10000)
		if er := writePrivate(rs[public], "unions", u); er != nil {
			return er
		}
		if _, er := e.MajorPowersEntry(rs[major], rs[master], byID, "load", 0, 0); er != nil {
			return er
		}
		if _, er := e.MajorPowersEntry(rs[major], rs[master], byID, "battle", 1, 0); er != nil {
			return er
		}
		if _, er := e.MajorPowersRelation(rs[major], rs[public], rs[victim], byID, "applyBeSlave", rs[master].ID, false, "真实求助测试"); er != nil {
			return er
		}
		if _, er := e.MajorPowersRelation(rs[major], rs[public], rs[master], byID, "approvalBeSlave", rs[victim].ID, true, ""); er != nil {
			return er
		}
		if er := e.WarPublicCollectSync(rs[public], rs[victim], rs); er != nil {
			return er
		}
		nodes := WarPublicCollectView(rs[public], rs[victim])
		if len(nodes) == 0 {
			return errors.New("no real nodes")
		}
		n := nodes[0]
		node, city, resource, total = n.ID, n.City, n.Resource, n.Total
		home := Get(rs[victim], 21041)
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
			return errors.New("unreachable")
		}
		return nil
	}))
	dispatch := func(acc string) error {
		return run(a, func(rs map[string]*storage.Role) error {
			if er := e.WarPublicCollectSync(rs[public], rs[acc], rs); er != nil {
				return er
			}
			_, er := e.WarPublicCollectDispatch(rs[public], rs[acc], rs, gameconfig.Row{"id": node, "cityTid": city, "soldierType": int64(1), "pathList": path})
			return er
		})
	}
	must(dispatch(victim))
	travel := int64(len(path)) * cfg.Constants.N("WAR_ROBBER_MOVE_DURATION")
	clock.Add(travel + 10)
	must(dispatch(enemy))
	clock.Add(travel)
	var args gameconfig.Row
	must(run(a, func(rs map[string]*storage.Role) error {
		if er := e.WarPublicCollectSync(rs[public], rs[enemy], rs); er != nil {
			return er
		}
		w, er := readWarPublic(rs[public])
		if er != nil {
			return er
		}
		n := w.Nodes[node]
		if n.BeatID != rs[victim].ID || n.BeatSequence != 1 || n.RoleID != rs[enemy].ID {
			return fmt.Errorf("no actual displacement: %+v", n)
		}
		if _, er = e.MajorHelperBest(rs[major], rs[victim], rs[master]); er != nil {
			return er
		}
		args = gameconfig.Row{"resId": node, "cityTid": city, "enemyId": rs[enemy].ID, "masterId": rs[master].ID}
		return nil
	}))
	fail := errors.New("intentional helper rollback")
	// A real losing aid also produces thanks; reject rollback so this probe
	// does not consume the single displacement used by the concurrent success.
	loseProbe := run(a, func(rs map[string]*storage.Role) error {
		rs[master].Set(Key(90041, 1), 500)
		out, er := e.MajorHelperBeat(rs[major], rs[public], rs[victim], rs[master], rs, args)
		if er != nil {
			return er
		}
		if out.Row.Win || out.Row.Type != 2 {
			return errors.New("losing real aid did not create thanks")
		}
		return fail
	})
	if !errors.Is(loseProbe, fail) {
		t.Fatal(loseProbe)
	}
	mustRollback := run(a, func(rs map[string]*storage.Role) error {
		_, er := e.MajorHelperBeat(rs[major], rs[public], rs[victim], rs[master], rs, args)
		if er != nil {
			return er
		}
		return fail
	})
	if !errors.Is(mustRollback, fail) {
		t.Fatal(mustRollback)
	}
	must(run(b, func(rs map[string]*storage.Role) error {
		s, er := e.helperState(rs[master])
		if er != nil {
			return er
		}
		if len(s.Rows) != 0 || Get(rs[victim], 1158) != 0 || Get(rs[master], Key(90041, 1)) != 50000 {
			return errors.New("rollback leaked helper state")
		}
		return nil
	}))
	var successes atomic.Int32
	errs := make(chan error, 16)
	var wg sync.WaitGroup
	var outcome MajorHelperOutcome
	var mu sync.Mutex
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := run(s, func(rs map[string]*storage.Role) error {
				o, er := e.MajorHelperBeat(rs[major], rs[public], rs[victim], rs[master], rs, args)
				if er == nil {
					mu.Lock()
					outcome = o
					mu.Unlock()
				}
				return er
			})
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Fatal(er)
	}
	if successes.Load() != 1 {
		t.Fatalf("battle accepted %d", successes.Load())
	}
	must(run(a, func(rs map[string]*storage.Role) error {
		w, er := readWarPublic(rs[public])
		if er != nil {
			return er
		}
		if Get(rs[victim], Key(13005, resource))+Get(rs[enemy], Key(13005, resource))+w.Nodes[node].Left != total {
			return errors.New("aid resource conservation")
		}
		s, er := e.helperState(rs[master])
		if er != nil {
			return er
		}
		if len(s.Rows) != 1 || s.Rows[0].Type != 2 || !s.Rows[0].Win || s.Rows[0].Claimed || Get(rs[victim], 1158) != 1 {
			return errors.New("helper producer incorrect")
		}
		return nil
	}))
	if er := run(a, func(rs map[string]*storage.Role) error {
		_, er := e.MajorHelperClaim(rs[master])
		if er != nil {
			return er
		}
		return fail
	}); !errors.Is(er, fail) {
		t.Fatal(er)
	}
	successes.Store(0)
	errs = make(chan error, 16)
	var award any
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := run(s, func(rs map[string]*storage.Role) error {
				out, er := e.MajorHelperClaim(rs[master])
				if er == nil {
					mu.Lock()
					award = out
					mu.Unlock()
				}
				return er
			})
			if er == nil {
				successes.Add(1)
			} else if !IsRefusal(er) {
				errs <- er
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		t.Fatal(er)
	}
	if successes.Load() != 1 {
		t.Fatalf("claim accepted %d", successes.Load())
	}
	c := open()
	defer c.Close()
	var projection map[string]any
	must(run(c, func(rs map[string]*storage.Role) error {
		r := rs[master]
		if Get(r, Key(13005, 110065)) != 1 {
			return fmt.Errorf("reward delta %d", Get(r, Key(13005, 110065)))
		}
		projection = map[string]any{}
		if er := e.MajorHelperProject(r, projection); er != nil {
			return er
		}
		r.Set(1158, 0)
		if _, er := e.MajorHelperClaim(r); !IsRefusal(er) {
			return errors.New("reopen duplicate claim accepted")
		}
		return nil
	}))
	clock.Add(7 * 86400)
	must(run(c, func(rs map[string]*storage.Role) error {
		s, er := e.helperState(rs[master])
		if er != nil {
			return er
		}
		if len(s.Rows) != 0 || s.Claimed != 0 || s.TotalClaims != 1 {
			return errors.New("weekly reset discarded lifetime claims or retained old reward")
		}
		v, er := e.helperState(rs[victim])
		if er != nil {
			return er
		}
		if v.Requests != 0 {
			return errors.New("weekly aid attempts not reset")
		}
		if _, er = e.MajorHelperClaim(rs[master]); !IsRefusal(er) {
			return errors.New("old week reward could be reclaimed")
		}
		return nil
	}))
	if file := os.Getenv("MAJOR_HELPER_CONSUMER_OUT"); file != "" {
		raw, er := json.MarshalIndent(map[string]any{"outcome": outcome.Data, "helper": outcome.Row, "claim": award, "projection": projection}, "", "  ")
		must(er)
		must(os.WriteFile(file, raw, 0600))
	}
	t.Log("real displacement -> aid once -> helper record -> reward once; rollback, 16-way concurrency and third Store reopen passed")
}
