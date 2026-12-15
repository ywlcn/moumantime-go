package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSkyBattleGuessEmptyDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := time.Unix(p+4*86400+100, 0)
	e.Now = func() time.Time { return now }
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
	prefix := fmt.Sprintf("sky-empty-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role {
		r := teamPveTestRole(t, e, time.Now().UnixNano()%1000000000000, account)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(13005, 101000), 5)
		return r
	}}
	tx := func(s *storage.Store, fn func(*storage.Role, *storage.Role) error) error {
		_, er := s.TransactionMany(initial, func(rs map[string]*storage.Role) error { return fn(rs[world], rs[account]) })
		return er
	}
	query := func(w, r *storage.Role) error {
		beforeWorld, _ := json.Marshal(w.Data)
		beforeActor, _ := json.Marshal(r.Data)
		v, er := e.SkyBattleGuess(w, r, "getGuess", 805, 1, nil)
		if er != nil {
			return er
		}
		m := v.(map[string]any)
		if len(m["candidateTeams"].([]any)) != 0 || len(m["myGuessTeamIds"].([]int64)) != 0 || m["guessed"] != false || m["rewardReceived"] != false {
			t.Error(v)
		}
		afterWorld, _ := json.Marshal(w.Data)
		afterActor, _ := json.Marshal(r.Data)
		if Get(r, Key(13005, 101000)) != 5 || string(beforeWorld) != string(afterWorld) || string(beforeActor) != string(afterActor) {
			t.Fatal("empty read created game state or assets")
		}
		return nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if er := tx(s, query); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	if er := tx(c, query); er != nil {
		t.Fatal(er)
	}
	if er := tx(c, func(w, r *storage.Role) error {
		for _, op := range []string{"setGuess", "guessReward"} {
			if _, er := e.SkyBattleGuess(w, r, op, 805, 1, []int64{1, 2, 3}); !IsRefusal(er) {
				t.Fatal("empty write accepted", op, er)
			}
		}
		if _, er := e.SkyBattleGuess(w, r, "getGuess", 805, 2, nil); !IsRefusal(er) {
			t.Fatal("unknown round accepted")
		}
		return writePrivate(r, skyBattleGuessKey, &SkyBattleGuessState{Period: p, Teams: []int64{1, 2, 3}})
	}); er != nil {
		t.Fatal(er)
	}
	if er := tx(c, func(w, r *storage.Role) error { _, er := e.SkyBattleGuess(w, r, "getGuess", 805, 1, nil); return er }); !IsRefusal(er) {
		t.Fatal("orphan ballot hidden", er)
	}
	if er := tx(c, func(w, r *storage.Role) error {
		saved, er := readPrivate[*SkyBattleGuessState](r, skyBattleGuessKey)
		if er != nil {
			return er
		}
		if len(saved.Teams) != 3 {
			t.Fatal("orphan ballot erased")
		}
		delete(r.Data, skyBattleGuessKey)
		return writePrivate(w, "sky-battle:guess-counts:v1", &skyBattleGuessBook{Period: p, Picks: map[int64][]int64{r.ID: {1, 2, 3}}})
	}); er != nil {
		t.Fatal(er)
	}
	if er := tx(c, func(w, r *storage.Role) error { _, er := e.SkyBattleGuess(w, r, "getGuess", 805, 1, nil); return er }); !IsRefusal(er) {
		t.Fatal("orphan aggregate votes hidden", er)
	}
	if er := tx(c, func(w, r *storage.Role) error {
		delete(w.Data, "sky-battle:guess-counts:v1")
		return writePrivate(w, skyBattleRoomKey, "invalid room shape")
	}); er != nil {
		t.Fatal(er)
	}
	if er := tx(c, func(w, r *storage.Role) error { _, er := e.SkyBattleGuess(w, r, "getGuess", 805, 1, nil); return er }); er == nil || IsRefusal(er) {
		t.Fatal("decode failure swallowed", er)
	}
}

func TestSkyBattleGuessEmptyKeepsPhaseAndLock(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := time.Unix(p+3*86400, 0)
	e.Now = func() time.Time { return now }
	world := &storage.Role{Attributes: map[string]any{}}
	actor := teamPveTestRole(t, e, 444, "empty-lock")
	actor.Set(Key(2004, 8029), 1)
	if _, er := e.SkyBattleGuess(world, actor, "getGuess", 805, 1, nil); !IsRefusal(er) {
		t.Fatal("early qualification accepted", er)
	}
	now = time.Unix(p+4*86400, 0)
	actor.Set(Key(2004, 8029), 0)
	if _, er := e.SkyBattleGuess(world, actor, "getGuess", 805, 1, nil); !IsRefusal(er) {
		t.Fatal("lock bypassed", er)
	}
	actor.Set(Key(2004, 8029), 1)
	writePrivate(world, skyBattleRoomKey, &SkyBattleRoomBook{Period: p - 7*86400})
	if _, er := e.SkyBattleGuess(world, actor, "getGuess", 805, 1, nil); er != nil {
		t.Fatal("stale empty room is current absence", er)
	}
}
