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

func TestYanFireBaseRosterConcurrentRollbackReopen(t *testing.T) {
	now := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC) // Monday 17:00 UTC+8, selection open.
	e := &Engine{Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	prefix := fmt.Sprintf("yan-base-%d", time.Now().UnixNano())
	world, leader, ordinary := prefix+"-world", prefix+"-leader", prefix+"-ordinary"
	init := map[string]func() *storage.Role{}
	for i, account := range []string{leader, ordinary} {
		id := int64(i + 1)
		account := account
		init[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 5038), 1)
			return r
		}
	}
	init[world] = func() *storage.Role {
		r := &storage.Role{ID: 3, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: leader, Job: 1}, 2: {ID: 2, Account: ordinary, Job: 4}}}}})
		return r
	}
	call := func(s *storage.Store, account, op string, camp int64) (any, error) {
		var out any
		_, err := s.TransactionMany(init, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireBase(roles[world], roles[account], op, YanFireActivityID, camp)
			return err
		})
		return out, err
	}
	data, err := call(a, leader, "getPlayerData", 0)
	if err != nil || data.(map[string]any)["selfRank"] != int64(1) {
		t.Fatalf("qualification: %v %v", data, err)
	}
	fixture := map[string]any{"getPlayerData": data}
	fixture["main"] = e.YanFireMain()
	fixture["detail"], err = e.YanFireDetail(init[leader]())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, ordinary, "selectChoose", 1); !IsRefusal(err) {
		t.Fatalf("ordinary selected: %v", err)
	}
	fail := errors.New("forced commit failure")
	if _, err = a.TransactionMany(init, func(roles map[string]*storage.Role) error {
		if _, err := e.YanFireBase(roles[world], roles[leader], "selectChoose", YanFireActivityID, 2); err != nil {
			return err
		}
		return fail
	}); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	data, err = call(a, leader, "enterChoose", 0)
	if err != nil || data.(map[string]any)["myCampId"] != int64(0) {
		t.Fatalf("rollback: %v %v", data, err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := call(s, leader, "selectChoose", int64(i%3+1))
			ch <- err
		}(i)
	}
	wg.Wait()
	close(ch)
	success := 0
	for err := range ch {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("concurrent selections=%d", success)
	}
	fixture["enterChoose"], err = call(a, leader, "enterChoose", 0)
	if err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	data, err = call(c, ordinary, "syncPlayerDt", 0)
	if err != nil || data.(map[string]any)["campId"].(int64) == 0 {
		t.Fatalf("member/reopen projection: %v %v", data, err)
	}
	fixture["syncPlayerDt"] = data
	if path := os.Getenv("YAN_FIRE_BASE_FIXTURE"); path != "" {
		out, err := json.Marshal(fixture)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, out, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// A later guild mutation cannot grant this week's frozen entitlement.
	outsider := &storage.Role{ID: 9, Account: prefix + "-new", Attributes: map[string]any{}}
	outsider.Set(Key(2004, 5038), 1)
	_, err = a.TransactionMany(init, func(roles map[string]*storage.Role) error {
		u, err := ReadUnions(roles[world])
		if err != nil {
			return err
		}
		u.Guilds[101].Members[9] = UnionMember{ID: 9, Account: outsider.Account, Job: 4}
		if err = writePrivate(roles[world], "unions", u); err != nil {
			return err
		}
		out, err := e.YanFireBase(roles[world], outsider, "getPlayerData", YanFireActivityID, 0)
		if err != nil {
			return err
		}
		if out.(map[string]any)["selfRank"] != int64(0) {
			t.Error("late member gained frozen eligibility")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	data, err = call(a, leader, "enterChoose", 0)
	if err != nil || data.(map[string]any)["myCampId"] != int64(0) {
		t.Fatalf("weekly reset: %v %v", data, err)
	}
	now = now.Add(8 * time.Hour)
	data, err = call(a, leader, "syncPlayerDt", 0)
	if err != nil || data.(map[string]any)["campId"] != int64(1) {
		t.Fatalf("deadline assignment: %v %v", data, err)
	}
	if _, err = call(a, leader, "selectChoose", 2); !IsRefusal(err) {
		t.Fatalf("selection after deadline: %v", err)
	}
}
