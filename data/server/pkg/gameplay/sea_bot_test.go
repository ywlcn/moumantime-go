package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaBotSharedAtomicBattle(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	prefix := fmt.Sprintf("sea-bot-%d", time.Now().UnixNano())
	acc, other, world := prefix+"a", prefix+"b", prefix+"w"
	inits := map[string]func() *storage.Role{}
	for i, name := range []string{acc, other, world} {
		inits[name] = func() *storage.Role {
			r := &storage.Role{ID: 95000 + int64(i), Account: name, Attributes: map[string]any{}}
			if name != world {
				r.Set(5001, 29)
				r.Set(1061, 1)
				r.Set(3061, now.Unix()-86400*30)
				r.Set(Key(2004, 6141), true)
				r.Set(Key(1022, 102001), true)
				r.Set(Key(1024, 1), 102001)
				r.Set(Key(10022, 102001), 1000000000)
				r.Set(Key(11022, 102001), 1000000000)
			}
			return r
		}
	}
	tx := func(st *storage.Store, fn func(map[string]*storage.Role) error) error {
		_, er := st.TransactionMany(inits, fn)
		return er
	}
	var match *SeaMatch
	err = tx(a, func(rs map[string]*storage.Role) error {
		r, w := rs[acc], rs[world]
		if v, er := e.SeaBotMatch(w, r); er != nil || v != nil {
			return fmt.Errorf("tutorial gate %v", er)
		}
		for _, actor := range []string{acc, other} {
			out, er := e.SeaGuideFight(rs[actor])
			if er != nil {
				return er
			}
			if !out.(map[string]any)["fightResult"].(battle.Result).Win {
				return errors.New("actual tutorial battle not won")
			}
		}
		var er error
		out, er := e.SeaWorld(w, r, "getMatchList", nil)
		if er != nil {
			return er
		}
		list := out.(map[string]any)["list"].([]*SeaMatch)
		if len(list) != 1 || list[0].PlayerID >= 0 || list[0].BotName == "" {
			return errors.New("NPC producer missing")
		}
		match = list[0]
		same, er := e.SeaBotMatch(w, rs[other])
		if er != nil || same.UUID != match.UUID {
			return errors.New("not shared")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	load := func(name string) *storage.Role {
		r, er := a.LoadOrCreate(name, inits[name])
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	initial, _ := readPrivate[seaBotState](load(world), "sea-bot:v1")
	original := map[int64]int64{}
	for i, id := range initial.Ship.AwardData.IDs {
		original[id] = initial.Ship.AwardData.Counts[i]
	}
	beforeActor := load(acc)
	nonce := fmt.Sprintf("%016x%032x", now.Unix(), 431)
	seq := int64(1)
	args := gameconfig.Row{"uuid": match.UUID, "targetPlayerId": match.PlayerID, "teamType": int64(5)}
	run := func(st *storage.Store, actor string, fail bool) error {
		return tx(st, func(rs map[string]*storage.Role) error {
			_, er := e.LimitedReceipt(rs[actor], nonce, seq, "seaTrade.fight", args, func(c *storage.Role) (any, error) { return e.SeaBotFight(rs[world], c, args) })
			if er != nil {
				return er
			}
			if fail {
				return errors.New("injected rollback")
			}
			return nil
		})
	}
	before, _ := json.Marshal(load(world))
	if er := run(a, acc, true); er == nil {
		t.Fatal("missing failure")
	}
	after, _ := json.Marshal(load(world))
	if string(before) != string(after) || Get(load(acc), 2309) != 0 {
		t.Fatal("failed battle leaked cargo/quota")
	}
	parallel := func(actor string) {
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := a
				if i%2 != 0 {
					st = b
				}
				errs <- run(st, actor, false)
			}(i)
		}
		wg.Wait()
		close(errs)
		for er := range errs {
			if er != nil {
				t.Fatal(er)
			}
		}
	}
	parallel(acc)
	first, _ := readPrivate[seaBotState](load(world), "sea-bot:v1")
	if first.Ship.BattleNum != 1 || Get(load(acc), 2309) != 1 {
		t.Fatal("replay repeated combat")
	}
	for i, id := range first.Ship.AwardData.IDs {
		if Get(load(acc), id)-Get(beforeActor, id)+first.Ship.AwardData.Counts[i] != original[id] {
			t.Fatal("cargo conservation", id)
		}
	}
	// A second real challenger consumes the same remaining cargo, not a cloned NPC.
	beforeOther := load(other)
	seq++
	parallel(other)
	last, _ := readPrivate[seaBotState](load(world), "sea-bot:v1")
	if last.Ship.BattleNum != 2 {
		t.Fatal("shared hit count")
	}
	for i, id := range last.Ship.AwardData.IDs {
		if Get(load(acc), id)-Get(beforeActor, id)+Get(load(other), id)-Get(beforeOther, id)+last.Ship.AwardData.Counts[i] != original[id] {
			t.Fatal("two challenger conservation", id)
		}
	}
	seq++
	now = now.Add(time.Hour)
	if er := run(a, acc, false); !IsRefusal(er) {
		t.Fatal("exhausted NPC accepted", er)
	}
	raw, _ := json.Marshal(load(world))
	info, er := e.SeaBotInfo(load(world), load(acc), match.UUID)
	if er != nil || len(info.(map[string]any)["giants"].([]map[string]any)) != 4 {
		t.Fatal("query", er)
	}
	raw2, _ := json.Marshal(load(world))
	if string(raw) != string(raw2) {
		t.Fatal("query mutated world")
	}
	wrong := load(acc)
	wrong.Set(1061, 2)
	if _, er = e.SeaBotInfo(load(world), wrong, match.UUID); !IsRefusal(er) {
		t.Fatal("cross server query")
	}
	// Natural day rotation creates a new real NPC; old IDs cannot read or battle it.
	now = now.Add(24 * time.Hour)
	if er = tx(a, func(rs map[string]*storage.Role) error {
		next, er := e.SeaBotMatch(rs[world], rs[acc])
		if er != nil {
			return er
		}
		if next == nil || next.UUID == match.UUID {
			return errors.New("daily producer failed")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	if _, er = e.SeaBotInfo(load(world), load(acc), match.UUID); !IsRefusal(er) {
		t.Fatal("stale uuid")
	}
	c := open()
	defer c.Close()
	saved, er := c.LoadOrCreate(world, inits[world])
	if er != nil {
		t.Fatal(er)
	}
	newState, _ := readPrivate[seaBotState](saved, "sea-bot:v1")
	if newState.Ship.BattleNum != 0 {
		t.Fatal("new day persisted incorrectly")
	}
	args["uuid"] = newState.Ship.UUID
	seq++
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			actor, st := acc, a
			if i%2 != 0 {
				actor, st = other, b
			}
			errs <- run(st, actor, false)
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	competed, _ := readPrivate[seaBotState](load(world), "sea-bot:v1")
	if competed.Ship.BattleNum != 2 || Get(load(acc), 2309) != 1 || Get(load(other), 2309) != 1 {
		t.Fatal("two actors raced shared cargo incorrectly")
	}
}
func TestSeaBotLossDoesNotAward(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Attributes: map[string]any{}}
	w := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 29)
	r.Set(1061, 1)
	r.Set(3061, now.Unix()-86400*30)
	r.Set(Key(2004, 6141), true)
	r.Set(Key(1022, 102001), true)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(10022, 102001), 1000000000)
	r.Set(Key(11022, 102001), 1000000000)
	if _, err = e.SeaGuideFight(r); err != nil {
		t.Fatal(err)
	}
	bot, err := e.SeaBotMatch(w, r)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := readPrivate[seaBotState](w, "sea-bot:v1")
	for i := range s.Ship.Team.Giants {
		s.Ship.Team.Giants[i].Attack = 1000000000000
		s.Ship.Team.Giants[i].HP = 10000000000000
		s.Ship.Team.Giants[i].MaxHP = 10000000000000
	}
	s.Ship.Team.Attack = 4000000000000
	s.Ship.Team.HP = 40000000000000
	if err = writePrivate(w, "sea-bot:v1", s); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(s.Ship.Cargo)
	out, err := e.SeaBotFight(w, r, gameconfig.Row{"uuid": bot.UUID, "targetPlayerId": bot.PlayerID, "teamType": int64(5)})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["fightResult"].(battle.Result).Win || len(out.(map[string]any)["awardData"].(*Award).IDs) != 0 || Get(r, 2309) != 1 {
		t.Fatal("loss fabricated win/reward")
	}
	s, _ = readPrivate[seaBotState](w, "sea-bot:v1")
	after, _ := json.Marshal(s.Ship.Cargo)
	if string(before) != string(after) || s.Ship.BattleNum != 0 {
		t.Fatal("loss deducted cargo")
	}
}
