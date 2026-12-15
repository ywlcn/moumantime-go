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

func TestYanFireAssistAtomicCampHistory(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC) // first battle second, UTC+8 34h.
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	prefix := fmt.Sprintf("yan-assist-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	if giant == 0 {
		t.Fatal("no actual giant")
	}
	initial := map[string]func() *storage.Role{account: func() *storage.Role {
		r := &storage.Role{ID: 101, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5038), 1)
		r.Set(Key(1022, giant), 1)
		r.Set(Key(52099, giant), 1)
		return r
	}, world: func() *storage.Role {
		r := &storage.Role{ID: 102, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Members: map[int64]UnionMember{101: {ID: 101, Account: account, Job: 1}}}}})
		return r
	}}
	call := func(s *storage.Store, op string, args YanFireBattleArgs) (any, error) {
		args.ActivityID = YanFireActivityID
		var out any
		_, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireBattleCommand(roles[world], roles[account], op, args)
			return err
		})
		return out, err
	}
	if _, err = call(a, "enter", YanFireBattleArgs{}); err != nil {
		t.Fatal(err)
	}
	r, err := a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	camp := Get(r, 16195)
	wire := fmt.Sprintf("3-813,%d", camp)
	scope, err := e.YanFireChatScope(r, wire)
	if err != nil {
		t.Fatal(err)
	}
	initial[scope] = func() *storage.Role { return ChatInitial(scope) }
	tile := cfg.Get("YanFireCamp", camp).N("born_city")
	invoke := func(s *storage.Store, fail error) error {
		_, err := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, err := e.YanFireAssist(rs[world], rs[account], rs[scope], 813, tile)
			if err != nil {
				return err
			}
			return fail
		})
		return err
	}
	failure := errors.New("assist rollback")
	if err = invoke(a, failure); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			results <- invoke(s, nil)
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("assist commits %d", wins)
	}
	room, err := a.LoadOrCreate(scope, initial[scope])
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := ChatRead(room, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ContentType != 13 || list[0].SenderID != 101 || list[0].Content != fmt.Sprintf("1|%d|1001|%d", camp, tile) {
		t.Fatalf("invalid actual assist history %+v", list)
	}
	r, err = a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 49195) != e.Sec() {
		t.Fatal("cooldown missing")
	}
	if _, err = e.YanFireChatScope(r, fmt.Sprintf("3-813,%d", camp%3+1)); !IsRefusal(err) {
		t.Fatal("foreign camp scope accepted")
	}
	now = now.Add(60 * time.Second)
	if err = invoke(a, nil); err != nil {
		t.Fatal(err)
	}
	a.Close()
	a = open()
	defer a.Close()
	room, err = a.LoadOrCreate(scope, initial[scope])
	if err != nil {
		t.Fatal(err)
	}
	list, _, err = ChatRead(room, 0)
	if err != nil || len(list) != 2 {
		t.Fatal("history reopen", len(list), err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.YanFireChatScope(r, wire); !IsRefusal(err) {
		t.Fatal("old week chat readable")
	}
}
