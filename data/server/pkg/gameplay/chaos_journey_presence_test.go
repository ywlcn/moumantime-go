package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestChaosJourneyPresenceDurable(t *testing.T) {
	e := teamPveTestEngine(t)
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
	prefix := fmt.Sprintf("chaos-presence-%d", time.Now().UnixNano())
	index := prefix + "-index"
	account := prefix + "-a"
	peer := prefix + "-b"
	maker := func(name string) *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, name)
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 101000), 3)
		return r
	}
	var ids sync.Map
	tx := func(s *storage.Store, name, op string, abort bool) (any, error) {
		var out any
		_, er := s.TransactionMany(map[string]func() *storage.Role{index: func() *storage.Role {
			return &storage.Role{ID: 9000000000818, Account: index, Attributes: map[string]any{}}
		}, name: func() *storage.Role { return maker(name) }}, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.ChaosJourneyExplore(rs[name], op, 818, 0, 0, 0)
			if err != nil {
				return err
			}
			ids.Store(name, rs[name].ID)
			if err = e.ChaosJourneyProjectPresence(rs[index], rs[name], out); err != nil {
				return err
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return out, er
	}
	if _, er := tx(a, account, "enter", true); er == nil {
		t.Fatal("rollback missing")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s, name := a, account
			if i%2 != 0 {
				s, name = b, peer
			}
			if _, er := tx(s, name, "enter", false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	v, er := tx(c, account, "enter", false)
	if er != nil {
		t.Fatal(er)
	}
	players := v.(map[string]any)["playerInfo"].(map[string]any)["regionPlayers"].([]any)
	id, _ := ids.Load(peer)
	if len(players) != 1 || players[0].(map[string]any)["playerId"] != id {
		t.Fatal("lost concurrent membership", players)
	}
	if _, er = tx(c, peer, "leave", true); er == nil {
		t.Fatal("leave rollback missing")
	}
	v, er = tx(c, account, "enter", false)
	if er != nil {
		t.Fatal(er)
	}
	if len(v.(map[string]any)["playerInfo"].(map[string]any)["regionPlayers"].([]any)) != 1 {
		t.Fatal("rollback leaked")
	}
	if _, er = tx(c, peer, "leave", false); er != nil {
		t.Fatal(er)
	}
	v, er = tx(c, account, "enter", false)
	if er != nil {
		t.Fatal(er)
	}
	if len(v.(map[string]any)["playerInfo"].(map[string]any)["regionPlayers"].([]any)) != 0 {
		t.Fatal("leave retained peer")
	}
	// A full destination must roll back both travel fee and private region.
	initial := map[string]func() *storage.Role{index: func() *storage.Role { return maker(index) }, account: func() *storage.Role { return maker(account) }}
	_, er = c.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		book, err := readPrivate[*ChaosJourneyPresence](rs[index], chaosJourneyPresenceKey)
		if err != nil {
			return err
		}
		for i := int64(1); i <= ChaosJourneyPresenceLimit; i++ {
			book.Players[i] = ChaosJourneyPresencePlayer{Region: 2, Seen: e.Sec()}
		}
		return writePrivate(rs[index], chaosJourneyPresenceKey, book)
	})
	if er != nil {
		t.Fatal(er)
	}
	_, er = c.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		out, err := e.ChaosJourneyProgress(rs[account], "goRegion", 818, 2, true)
		if err != nil {
			return err
		}
		return e.ChaosJourneyProjectPresence(rs[index], rs[account], out)
	})
	if !IsRefusal(er) {
		t.Fatal("full region travel not refused", er)
	}
	_, er = c.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		state, err := readPrivate[*ChaosJourneyExploreState](rs[account], chaosJourneyStateKey)
		if err != nil {
			return err
		}
		if state.Region != 1 || Get(rs[account], Key(13005, 101000)) != 3 {
			t.Fatal("capacity refusal leaked fee/region", state)
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
}

func TestChaosJourneyPresenceBoundedLease(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	actor := teamPveTestRole(t, e, 1001, "bounded")
	actor.Set(Key(2004, 8022), 1)
	actor.Set(Key(1024, 1), 102001)
	world := &storage.Role{ID: 999, Account: "index", Attributes: map[string]any{}}
	out, er := e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
	if er != nil {
		t.Fatal(er)
	}
	p, _, _ := e.activityPeriod()
	book := &ChaosJourneyPresence{Period: p, Players: map[int64]ChaosJourneyPresencePlayer{}}
	for i := int64(1); i <= ChaosJourneyPresenceLimit; i++ {
		book.Players[i] = ChaosJourneyPresencePlayer{Region: 1, Seen: e.Sec()}
	}
	if er = writePrivate(world, chaosJourneyPresenceKey, book); er != nil {
		t.Fatal(er)
	}
	if er = e.ChaosJourneyProjectPresence(world, actor, out); !IsRefusal(er) {
		t.Fatal("capacity should refuse", er)
	}
	now = now.Add(time.Duration(ChaosJourneyPresenceLease) * time.Second)
	if er = e.ChaosJourneyProjectPresence(world, actor, out); er != nil {
		t.Fatal(er)
	}
	got, _ := readPrivate[*ChaosJourneyPresence](world, chaosJourneyPresenceKey)
	if len(got.Players) != 1 {
		t.Fatal("leases not pruned", len(got.Players))
	}
	// Moving the real actor updates the indexed region; stale region entry is gone.
	own, _ := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	own.Region = 2
	writePrivate(actor, chaosJourneyStateKey, own)
	if er = e.ChaosJourneyProjectPresence(world, actor, out); er != nil {
		t.Fatal(er)
	}
	got, _ = readPrivate[*ChaosJourneyPresence](world, chaosJourneyPresenceKey)
	if got.Players[actor.ID].Region != 2 {
		t.Fatal("move not reflected")
	}
	// An old entered save whose display lease was lost re-registers on its next
	// real activity request without resetting score, pending event or region.
	own.Score = 27
	writePrivate(actor, chaosJourneyStateKey, own)
	writePrivate(world, chaosJourneyPresenceKey, &ChaosJourneyPresence{Period: p, Players: map[int64]ChaosJourneyPresencePlayer{}})
	out, er = e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
	if er != nil {
		t.Fatal(er)
	}
	if er = e.ChaosJourneyProjectPresence(world, actor, out); er != nil {
		t.Fatal(er)
	}
	got, _ = readPrivate[*ChaosJourneyPresence](world, chaosJourneyPresenceKey)
	own, _ = readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if got.Players[actor.ID].Region != 2 || own.Score != 27 {
		t.Fatal("migration reset progress")
	}
	now = now.Add(7 * 24 * time.Hour)
	if er = e.ChaosJourneyProjectPresence(world, actor, out); er != nil {
		t.Fatal(er)
	}
	got, _ = readPrivate[*ChaosJourneyPresence](world, chaosJourneyPresenceKey)
	if len(got.Players) != 0 {
		t.Fatal("old period retained")
	}
}
