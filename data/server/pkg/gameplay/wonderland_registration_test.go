package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"

	"testing"
	"time"
)

func TestWonderlandRegistrationDurable(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-registration-%d", time.Now().UnixNano())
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
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account, Job: 4}
		}
		return writePrivate(rs[world], "unions", u)
	}))
	now = p + 86400 - 901
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819)
		if er != nil {
			return er
		}
		if len(rs[world].Data[wonderRegistrationKey]) > 0 {
			return errors.New("early snapshot")
		}
		return nil
	}))
	now++
	abort := errors.New("forced rollback")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.UnionCommand(rs[world], rs, rs[accounts[1]], "leave", map[string]any{}); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal("guild and registration rollback", er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := e.freezeWonderlandRegistration(rs[world]); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		if len(rs[world].Data[wonderRegistrationKey]) > 0 {
			return errors.New("registration escaped rollback")
		}
		current, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		if current.ForRole(rs[accounts[1]].ID) == nil {
			return errors.New("guild mutation escaped rollback")
		}
		return nil
	}))
	// Exercise production guild mutation hook before the actor's first 819 query.
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.UnionCommand(rs[world], rs, rs[accounts[1]], "leave", map[string]any{})
		return er
	}))
	must(tx(a, func(rs map[string]*storage.Role) error {
		current, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		if current.ForRole(rs[accounts[1]].ID) != nil {
			return errors.New("real quit failed")
		}
		frozen, er := readWonderlandUnions(rs[world], p)
		if er != nil {
			return er
		}
		if frozen.ForRole(rs[accounts[0]].ID) == nil {
			return errors.New("quit lost frozen identity")
		}
		return nil
	}))
	now = p + 86400 - 300
	must(tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.WonderlandFoundation(rs[world], rs[accounts[0]], "getUserData", 819)
		if !IsRefusal(er) {
			return errors.New("exact five minute boundary accepted")
		}
		return nil
	}))
	now++
	check := func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			r := rs[account]
			before, _ := json.Marshal(r)
			result, er := e.WonderlandActivityGroup(rs[world], r, 819)
			if er != nil {
				return er
			}
			data := result.(map[string]any)
			if data["myUnionId"] != int64(778) || len(data["joinMemberList"].([]any)) != 0 {
				return fmt.Errorf("preparation identity %+v", data)
			}
			after, _ := json.Marshal(r)
			if string(before) != string(after) || len(r.Data[wonderUserKey]) > 0 || Get(r, Key(13005, 170120)) != 100 {
				return errors.New("preparation mutated actor")
			}
		}
		if len(rs[world].Data[wonderWorldKey]) > 0 {
			return errors.New("fabricated participation")
		}
		return nil
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			errs <- tx(s, check)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		must(er)
	}
	third := open()
	defer third.Close()
	must(tx(third, check))
	now = p + 86400
	must(tx(third, func(rs map[string]*storage.Role) error {
		for _, account := range accounts {
			if _, er := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); er != nil {
				return er
			}
		}
		out, er := e.WonderlandRoster(rs[world], rs[accounts[0]], rs, 819, 778, nil)
		if er != nil {
			return er
		}
		rows := out.(map[string]any)["userData"].([]map[string]any)
		if len(rows) != 2 || rows[0]["pos"] != int64(4) {
			return fmt.Errorf("frozen roster %+v", rows)
		}
		group, er := e.WonderlandActivityGroup(rs[world], rs[accounts[0]], 819)
		if er != nil {
			return er
		}
		if len(group.(map[string]any)["joinMemberList"].([]any)) != 2 {
			return errors.New("active participants missing")
		}
		for _, account := range accounts {
			if Get(rs[account], Key(13005, 170120)) != 100 {
				return errors.New("entry granted assets")
			}
		}
		return nil
	}))
}
