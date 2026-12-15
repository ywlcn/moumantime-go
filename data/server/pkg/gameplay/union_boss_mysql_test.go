package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestUnionBossMySQLConcurrentClaim(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("storage integration not enabled")
	}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC) }}
	stamp := time.Now().UnixNano()
	a, b, shared := fmt.Sprintf("boss-test-%d-a", stamp), fmt.Sprintf("boss-test-%d-b", stamp), fmt.Sprintf("boss-test-%d-registry", stamp)
	inits := map[string]func() *storage.Role{}
	for i, account := range []string{a, b} {
		id := stamp + int64(i)
		inits[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			for _, mod := range []int64{116, 2031, 2032} {
				r.Set(Key(2004, mod), 1)
			}
			r.Set(Key(1022, 102001), 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(10022, 102001), 10000000)
			r.Set(Key(11022, 102001), 100000000)
			return r
		}
	}
	inits[shared] = func() *storage.Role {
		r := &storage.Role{ID: stamp + 2, Account: shared, Attributes: map[string]any{}}
		g := &UnionData{ID: 1000001, Level: 1, Leader: stamp, Members: map[int64]UnionMember{stamp: {ID: stamp, Account: a, Job: 1}, stamp + 1: {ID: stamp + 1, Account: b, Job: 4}}}
		e.unionBossDay(g)
		g.Boss.Mile = 99
		g.Boss.LeftHP = 1
		if err := writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{g.ID: g}}); err != nil {
			panic(err)
		}
		return r
	}
	call := func(account, op string, args map[string]any) error {
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.UnionCommand(rs[shared], rs, rs[account], "boss:"+op, args)
			return err
		})
		return err
	}
	if err = call(a, "fight", nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, account := range []string{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- call(account, "gainBoxAward", map[string]any{"stageTid": int64(2), "index": int64(1)})
		}()
	}
	wg.Wait()
	close(results)
	accepted, refused := 0, 0
	for err := range results {
		if err == nil {
			accepted++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if accepted != 1 || refused != 1 {
		t.Fatal("same box not serialized", accepted, refused)
	}
	other, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	saved, err := other.LoadOrCreate(shared, inits[shared])
	if err != nil {
		t.Fatal(err)
	}
	u, err := ReadUnions(saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Guilds[1000001].Boss.Boxes[2].Records) != 1 {
		t.Fatal("box claim did not persist exactly once")
	}
	if err = call(a, "fight", nil); !IsRefusal(err) {
		t.Fatal("repeat challenge accepted", err)
	}
	t.Log("real MySQL shared fight, concurrent same-box claim, refusal rollback, Redis-backed reopen passed")
}
