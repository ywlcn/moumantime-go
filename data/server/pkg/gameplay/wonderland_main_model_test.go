package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWonderlandMainModelDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-model-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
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
		for _, account := range accounts {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account}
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
			out, er := e.WonderlandRank(rs[world], rs[accounts[0]], rs, kind, func() int64 {
				if kind == 1611 {
					return 1
				}
				return 0
			}())
			if er != nil {
				return er
			}
			if out.RankMsg.MyRank != 1 || out.RankMsg.MyValue != "9" {
				return fmt.Errorf("rank wrong %+v", out)
			}
		}
		return nil
	}
	groupCheck := func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			user, er := e.WonderlandFoundation(rs[world], rs[account], "getUserData", 819)
			if er != nil {
				return er
			}
			data := user.(map[string]any)["userData"].(map[string]any)
			if list, ok := data["mallInfo"].([]any); !ok || list == nil || len(list) != 0 {
				return errors.New("missing actual empty mall model")
			}
		}
		out, er := e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819)
		if er != nil {
			return er
		}
		v := out.(map[string]any)
		if v["groupId"] != int64(778) || v["myUnionId"] != int64(778) || len(v["joinMemberList"].([]any)) != 2 || len(v["unionInfoList"].([]any)) != 1 {
			return fmt.Errorf("group wrong %+v", v)
		}
		return nil
	}
	must(tx(a, groupCheck))
	if er := tx(a, func(rs map[string]*storage.Role) error {
		u, er := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if er != nil {
			return er
		}
		u.TriggerMalls = []any{map[string]any{"canBuyTimes": 1}}
		if er = writePrivate(rs[accounts[0]], wonderUserKey, u); er != nil {
			return er
		}
		_, er = e.WonderlandFoundation(rs[world], rs[accounts[0]], "getUserData", 819)
		return er
	}); !IsRefusal(er) {
		t.Fatal("unconfigured offer", er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u, er := readPrivate[*WonderlandUser](rs[accounts[0]], wonderUserKey)
		if er != nil {
			return er
		}
		if u.TriggerMalls == nil || len(u.TriggerMalls) != 0 {
			return errors.New("mall persistence or rollback")
		}
		return nil
	}))
	if er := tx(a, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		delete(u.Guilds[778].Members, rs[accounts[0]].ID)
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		_, er = e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819)
		return er
	}); !IsRefusal(er) {
		t.Fatal("changed group membership", er)
	}
	must(tx(a, groupCheck))
	var groupWG sync.WaitGroup
	for i := 0; i < 12; i++ {
		groupWG.Add(1)
		go func(i int) {
			defer groupWG.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := tx(s, groupCheck); er != nil {
				t.Error(er)
			}
		}(i)
	}
	groupWG.Wait()
	erGroup := tx(a, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		u.Guilds[778].Exp = 7
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		if _, er = e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819); er != nil {
			return er
		}
		return errors.New("rollback group")
	})
	if erGroup == nil {
		t.Fatal("group rollback missing")
	}
	third := open()
	defer third.Close()
	must(tx(third, func(rs map[string]*storage.Role) error {
		out, er := e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819)
		if er != nil {
			return er
		}
		if out.(map[string]any)["unionExp"] != int64(0) {
			return errors.New("group exp escaped rollback")
		}
		return groupCheck(rs)
	}))
	must(tx(a, check))
	_, end, _ := e.activityPeriod()
	now = end
	// The display-page read must neither enroll nor alter existing saved state.
	beforeDisplay := func(rs map[string]*storage.Role) error {
		beforeW, _ := json.Marshal(rs[world])
		beforeA, _ := json.Marshal(rs[accounts[0]])
		if er := groupCheck(rs); er != nil {
			return er
		}
		if _, er := e.WonderlandFoundation(rs[world], rs[accounts[0]], "getUserData", 819); er != nil {
			return er
		}
		afterW, _ := json.Marshal(rs[world])
		afterA, _ := json.Marshal(rs[accounts[0]])
		if string(beforeW) != string(afterW) || string(beforeA) != string(afterA) {
			return errors.New("display read mutated role")
		}
		return nil
	}
	// Legacy display-only records project an empty list without writing a migration.
	must(tx(a, func(rs map[string]*storage.Role) error {
		u, er := readPrivate[*WonderlandUser](rs[accounts[1]], wonderUserKey)
		if er != nil {
			return er
		}
		u.TriggerMalls = nil
		return writePrivate(rs[accounts[1]], wonderUserKey, u)
	}))
	must(tx(a, beforeDisplay))
	for _, op := range []string{"getUserData", "enterActivity"} {
		if er := tx(a, func(rs map[string]*storage.Role) error {
			delete(rs[accounts[1]].Data, wonderUserKey)
			_, er := e.WonderlandFoundation(rs[world], rs[accounts[1]], op, 819)
			return er
		}); !IsRefusal(er) {
			t.Fatal("display missing participant", op, er)
		}
	}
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
			if er := tx(store, func(rs map[string]*storage.Role) error {
				if er := beforeDisplay(rs); er != nil {
					return er
				}
				return check(rs)
			}); er != nil {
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
	must(tx(c, check))
	must(tx(c, beforeDisplay))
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
}
