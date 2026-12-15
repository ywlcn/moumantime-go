package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func TestMailRoutesConcurrentRewardAndReopen(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if file != "" {
			s, err = storage.OpenConfig(file)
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
	if file != "" {
		b = open()
		defer b.Close()
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	account := fmt.Sprintf("mail-night-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	var uid int64
	r, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 125), 1)
		var err error
		uid, err = e.DeliverMail(r, "verified-test-source", 2, "", &gameplay.Award{IDs: []int64{100001}, Counts: []int64{37}})
		if err != nil {
			return err
		}
		again, err := e.DeliverMail(r, "verified-test-source", 2, "", nil)
		if again != uid {
			return fmt.Errorf("delivery retry duplicated")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	before := gameplay.Get(r, gameplay.Key(13005, 100001))
	registry := func(s *storage.Store) *message.Registry {
		return game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	}
	regA, regB := registry(a), registry(b)
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(&message.Session{Account: account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "mail", Operation: op, Data: data})
	}
	denied, err := call(regA, "delete", map[string]any{"mailUid": uid})
	if err != nil || denied.Response.Code == nil {
		t.Fatal("unclaimed mail deleted", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, reg := range []*message.Registry{regA, regB} {
		wg.Add(1)
		go func(reg *message.Registry) {
			defer wg.Done()
			out, err := call(reg, "getReward", map[string]any{"mailUid": uid})
			if err == nil && out.Response.Code != nil {
				err = fmt.Errorf("claim refused")
			}
			if err == nil {
				found := false
				for _, push := range out.Pushes {
					if push.OpCode == 551 {
						found = true
					}
				}
				if !found {
					err = fmt.Errorf("mail refresh absent")
				}
			}
			results <- err
		}(reg)
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	loaded, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(loaded, gameplay.Key(13005, 100001)) != before+37 {
		t.Fatal("mail rewarded more than once")
	}
	list, err := e.MailList(loaded)
	if err != nil || len(list) != 1 || !list[0].Read || !list[0].Rewarded {
		t.Fatal("mail state lost", err)
	}
	out, err := call(regA, "deleteAll", map[string]any{"mailType": int64(1)})
	if err != nil || out.Response.Code != nil {
		t.Fatal("delete all", err)
	}
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		again, err := e.DeliverMail(r, "verified-test-source", 2, "", nil)
		if again != uid {
			return fmt.Errorf("deleted mail redelivered")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	list, err = e.MailList(loaded)
	if err != nil || len(list) != 0 {
		t.Fatal("deleted mail restored", err)
	}
	var noAward, expired int64
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		var err error
		noAward, err = e.DeliverMail(r, "read-test", 2, "", nil)
		if err != nil {
			return err
		}
		old := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Now().Add(-31 * 24 * time.Hour) }}
		expired, err = old.DeliverMail(r, "expired-test", 2, "", &gameplay.Award{IDs: []int64{100001}, Counts: []int64{999}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		op   string
		data any
		ok   bool
	}{
		{"getReward", map[string]any{"mailUid": expired}, false},
		{"getReward", map[string]any{"mailUid": noAward}, false},
		{"read", map[string]any{"mailUid": noAward}, true},
		{"getAllReward", nil, true},
		{"delete", map[string]any{"mailUid": noAward}, true},
		{"read", map[string]any{"mailUid": "invalid"}, false},
	} {
		out, err := call(regA, tc.op, tc.data)
		if err != nil || (out.Response.Code == nil) != tc.ok {
			t.Fatal(tc.op, err, out.Response.Code)
		}
	}
}
