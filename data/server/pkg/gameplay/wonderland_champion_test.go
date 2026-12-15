package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWonderlandChampionDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	prefix := fmt.Sprintf("wonder-champion-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-c"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(35001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(7001, "leader-before")
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170120), 100)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	must := func(er error) {
		t.Helper()
		if er != nil {
			t.Fatal(er)
		}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Leader: 35001, Flag: 1, Members: map[int64]UnionMember{}}}}
		u.Guilds[779] = &UnionData{ID: 779, Leader: 35003, Members: map[int64]UnionMember{35003: {ID: 35003, Account: accounts[2], Job: 1}}}
		for _, account := range accounts[:2] {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account, Job: 1}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		return nil
	}))

	must(tx(a, func(rs map[string]*storage.Role) error {
		return wonderClearFloorTest(e, rs[world], rs[accounts[0]], func() { now++ })
	}))
	check := func(rs map[string]*storage.Role) error {
		for _, kind := range []int64{1610, 1611} {
			out, er := e.WonderlandRank(rs[world], rs[accounts[0]], rs, kind, 0)
			if er != nil {
				return er
			}
			if out.RankMsg.MyRank != 1 || out.RankMsg.MyValue != "9" {
				return fmt.Errorf("rank wrong %+v", out)
			}
		}
		_, end, _ := e.activityPeriod()
		if now >= end {
			for _, viewer := range accounts {
				out, er := e.WonderlandRoster(rs[world], rs[viewer], rs, 819, 778, nil)
				if er != nil {
					return er
				}
				rows := out.(map[string]any)["userData"].([]WonderlandChampionMember)
				if len(rows) != 2 || rows[0].UserID != 35001 || rows[0].Score != 9 || rows[0].UnionData.BoatLevel != 1 || rows[0].Power <= 0 || rows[0].CanPveInviteNum != 0 {
					return fmt.Errorf("bad frozen members %+v", rows)
				}
			}
		}
		return nil
	}
	must(tx(a, check))
	_, end, _ := e.activityPeriod()
	now = end
	er := tx(a, func(rs map[string]*storage.Role) error {
		if er := check(rs); er != nil {
			return er
		}
		return errors.New("rollback")
	})
	if er == nil {
		t.Fatal("missing rollback")
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		f, er := readPrivate[*WonderlandRanks](rs[world], "wonderland:rank:1")
		if er != nil {
			return er
		}
		if f != nil {
			return errors.New("snapshot escaped rollback")
		}
		return nil
	}))
	var wg sync.WaitGroup
	var successes atomic.Int32
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			if er := tx(store, check); er != nil {
				errs <- er
			} else {
				successes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	if successes.Load() != 12 {
		t.Fatal("rank reads", successes.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error { rs[accounts[0]].Set(7001, "leader-after"); return nil }))
	must(tx(c, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[778].Members, 35002)
		return writePrivate(rs[world], "unions", u)
	}))
	must(tx(c, check))
	for _, uid := range []int64{0, 779, 999} {
		if er := tx(c, func(rs map[string]*storage.Role) error {
			_, er := e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, uid, nil)
			return er
		}); !IsRefusal(er) {
			t.Fatal("invalid champion", uid, er)
		}
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, 778, []int64{35001, 35001})
		return er
	}); !IsRefusal(er) {
		t.Fatal("duplicate", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		rs[accounts[2]].Set(1061, 2)
		_, er := e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, 778, nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("foreign server", er)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		out, er := e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, 778, []int64{35002})
		if er != nil {
			return er
		}
		if len(out.(map[string]any)["userData"].([]WonderlandChampionMember)) != 1 {
			return errors.New("subset")
		}
		return nil
	}))
	must(tx(c, func(rs map[string]*storage.Role) error {
		f, er := readPrivate[*WonderlandRanks](rs[world], "wonderland:rank:1")
		if er != nil {
			return er
		}
		if f == nil || len(f.Personal) != 1 || len(f.Union) != 1 || f.Union[0].Data["masterName"] != "leader-before" {
			return errors.New("frozen metadata changed")
		}
		return nil
	}))
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandRank(rs[world], rs[accounts[0]], rs, 1610, 1)
		return er
	}); !IsRefusal(er) {
		t.Fatal("partition", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, _, _, er := e.WonderlandExplore(rs[world], rs[accounts[0]], 819, WonderlandPosition{24, 13})
		return er
	}); !IsRefusal(er) {
		t.Fatal("closed exploration", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		f, er := readPrivate[*WonderlandRanks](rs[world], "wonderland:rank:1")
		if er != nil {
			return er
		}
		f.Members = nil
		if er = writePrivate(rs[world], "wonderland:rank:1", f); er != nil {
			return er
		}
		_, er = e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, 778, nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("legacy snapshot invented roster", er)
	}
	must(tx(c, check))
	if er := tx(c, func(rs map[string]*storage.Role) error {
		delete(rs[accounts[2]].Data, wonderUserKey)
		_, er := e.WonderlandRoster(rs[world], rs[accounts[2]], rs, 819, 778, nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("unregistered participant", er)
	}
	_, _, show := e.activityPeriod()
	now = show
	if er := tx(c, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandRoster(rs[world], rs[accounts[0]], rs, 819, 778, nil)
		return er
	}); !IsRefusal(er) {
		t.Fatal("expired roster", er)
	}
}
