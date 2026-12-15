package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func ployEconomyTestRole() *storage.Role {
	r := ployTestRole()
	r.Set(Key(2004, 8033), 1)
	// Fixture represents an existing economic mythic strategy, not a grant bypass.
	for _, id := range []int64{123099, 123100, 123101} {
		r.Set(Key(16122, id), 1)
		r.Set(Key(9122, id), true)
	}
	return r
}
func TestPloyMythPrerequisiteRealCostEffectsAndUnsupportedAtomicRefusal(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	r.Set(Key(2004, 8005), 1)
	front := e.Config.Get("MythPloyFront", 1)
	r.Set(Key(13005, front.N("cost_item")), front.N("cost_count"))
	beforePower, _ := e.PloyPower(r)
	beforeGiant, err := e.combatGiant(r, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.PloyMythFront(r, 1); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, front.N("cost_item"))) != 0 || Get(r, Key(21122, 1)) != 1 {
		t.Fatal("front asset/state not committed")
	}
	var attack int64
	if err := e.PloyEffects(r, func(effect, arg, v int64) error {
		if effect == 1014 {
			attack += v
		}
		return nil
	}); err != nil || attack <= 0 {
		t.Fatal("front actual attack effect missing", attack, err)
	}
	afterGiant, err := e.combatGiant(r, 102001, 1)
	if err != nil || afterGiant.Attack <= beforeGiant.Attack {
		t.Fatal("front skill not applied to real combat giant", beforeGiant.Attack, afterGiant.Attack, err)
	}
	afterPower, err := e.PloyPower(r)
	if err != nil || afterPower-beforePower != front.N("power") {
		t.Fatal("front power", beforePower, afterPower, err)
	}
	before, _ := json.Marshal(r)
	if err := e.PloyMythFront(r, 1); err == nil {
		t.Fatal("repeated front charged")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refusal changed costs or state")
	}
	front2 := e.Config.Get("MythPloyFront", 2)
	r.Set(Key(13005, front2.N("cost_item")), front2.N("cost_count"))
	if err := e.PloyMythFront(r, 2); err != nil {
		t.Fatal("155/156 front should unlock", err)
	}
	team := &battle.Team{Bonuses: map[int64]int64{}}
	if err := e.PloyMythFrontTeam(r, team); err != nil || team.Bonuses[155] <= 0 {
		t.Fatal("front 155 bonus missing", team.Bonuses, err)
	}
	// Activation still requires all six fronts.
	if err := e.PloyMythLevelUp(r, 123091); err == nil {
		t.Fatal("activation with incomplete fronts succeeded")
	}
}

func TestPloyMythEquipIntoSlotAndEffects(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	r.Set(Key(2004, 8005), 1)
	const id int64 = 123091
	for _, front := range e.Config.Tables["MythPloyFront"] {
		if front.N("myth_ploy") != id {
			continue
		}
		r.Set(Key(13005, front.N("cost_item")), front.N("cost_count"))
		if err := e.PloyMythFront(r, front.N("tid")); err != nil {
			t.Fatal(front.N("tid"), err)
		}
	}
	r.Set(Key(13005, 123092), e.Config.Constants.N("MYTH_ACTIVATE_COST_NUM"))
	if err := e.PloyMythLevelUp(r, id); err != nil {
		t.Fatal(err)
	}
	if err := e.PloyEquip(r, id, 1); err != nil {
		t.Fatal("myth equip", err)
	}
	if Get(r, Key(3122, 1)) != id || Get(r, Key(2122, 1)) != 1 || Get(r, Key(14122, 1)) != 1 {
		t.Fatal("slot not equipped", Get(r, Key(3122, 1)), Get(r, Key(2122, 1)))
	}
	if err := e.PloyEffects(r, func(effect, arg, value int64) error { return nil }); err != nil {
		t.Fatal("equipped myth broke effect projection", err)
	}
}

func TestPloyMythFrontActualCombatRatioAndEconomicFrontRefusal(t *testing.T) {
	e := ployTestEngine(t)
	r := ployTestRole()
	r.Set(Key(2004, 8005), 1)
	r.Set(Key(2004, 8033), 1)
	r.Set(Key(13005, 123092), 20)
	r.Set(Key(13005, 123098), 1000)
	front101 := e.Config.Get("MythPloyFront", 101)
	r.Set(Key(13005, front101.N("cost_item")), front101.N("cost_count"))
	if err := e.PloyMythFront(r, 101); err != nil {
		t.Fatal("flat126 front should unlock", err)
	}
	flat := &battle.Team{Bonuses: map[int64]int64{}}
	if err := e.PloyMythFrontTeam(r, flat); err != nil || flat.Bonuses[126] <= 0 {
		t.Fatal("front 126 bonus missing", flat.Bonuses, err)
	}
	a := battle.Team{Attack: 1000000, HP: 100000000000000, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 100, Level: 1, HP: 100000000000000, MaxHP: 100000000000000}}}
	b := battle.Team{BossTid: e.Config.Tables["FightBoss"][0].N("tid"), Attack: 1, HP: 100000000000000}
	base, err := battle.RunRounds(e.Config, a, b, 7, 1)
	if err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, e.Config.Get("MythPloyFront", 6).N("cost_item")), e.Config.Get("MythPloyFront", 6).N("cost_count"))
	if err := e.PloyMythFront(r, 6); err != nil {
		t.Fatal(err)
	}
	if err := e.PloyMythFrontTeam(r, &a); err != nil {
		t.Fatal(err)
	}
	if a.Bonuses[103] <= 0 || a.Bonuses[104] <= 0 {
		t.Fatal(a.Bonuses)
	}
	boost, err := battle.RunRounds(e.Config, a, b, 7, 1)
	if err != nil || boost.Damage <= base.Damage {
		t.Fatal("front ratio never affected damage", base.Damage, boost.Damage, err)
	}
}
func TestPloyEconomyStatesProductionResearchMarketRewardRecovery(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1800000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	r := ployEconomyTestRole()
	states, err := e.PloyEconomyGetStates(r)
	if err != nil || len(states) != 3 {
		t.Fatal(states, err)
	}
	for _, s := range states {
		if s.UseCount != 3 || s.NextRecoverTime != 0 || s.MaxCount != 3 || s.RecoverSec != 180000 || s.MythNeedUseCount != 3 {
			t.Fatal(s)
		}
	}
	revision := Get(r, 24122)
	if _, err := e.PloyEconomyGetStates(r); err != nil || Get(r, 24122) != revision {
		t.Fatal("unchanged polling loops revision", err)
	}
	if _, err := e.PloyEconomyUse(r, 123099); err == nil {
		t.Fatal("charge consumed with no production")
	}
	r.Set(Key(3020, 402), 1)
	r.Set(Key(2020, 402), 1)
	r.Set(Key(4020, 402), 10)
	r.Set(5020, now)
	p, err := e.productionProps(r, 402)
	if err != nil {
		t.Fatal(err)
	}
	active, _, _ := e.ployEconomyRows(r, 123099)
	amount := int64(math.Floor(p[213]*1000)) * active.N("effectSec") / 1000
	resource := e.Config.Get("Build", 402).N("res_tid")
	before := Get(r, Key(13005, resource))
	use, err := e.PloyEconomyUse(r, 123099)
	if err != nil || amount <= 0 || Get(r, Key(13005, resource))-before != amount || use.State.UseCount != 2 || use.State.NextRecoverTime != now+180000 || use.State.MythProgress != 1 {
		t.Fatal(use, amount, err)
	}
	if Get(r, 5020) != now {
		t.Fatal("instant production advanced real clock")
	}
	// Upgrading the active skill does not reissue its initial three free charges.
	r.Set(Key(16122, 123099), 2)
	states, err = e.PloyEconomyGetStates(r)
	if err != nil || states[0].UseCount != 2 {
		t.Fatal("upgrade reset charges", states, err)
	}
	for _, timer := range [][2]int64{{3012, 5012}, {2107, 5107}, {1311, 4311}} {
		r.Set(timer[0], 1)
		r.Set(timer[1], now+500000)
	}
	for i := 0; i < 3; i++ {
		use, err = e.PloyEconomyUse(r, 123100)
		if err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 5012) != now+500000-3*27000 || Get(r, 5107) != Get(r, 5012) || Get(r, 4311) != Get(r, 5012) || use.State.PendingRewardCount != 1 || use.State.MythProgress != 0 {
		t.Fatal("research actual timing", use)
	}
	if _, err := e.PloyEconomyUse(r, 123100); err == nil {
		t.Fatal("fourth use without recovery")
	}
	_, myth, _ := e.ployEconomyRows(r, 123100)
	claim, err := e.PloyEconomyClaim(r, 123100)
	if err != nil || claim.State.PendingRewardCount != 0 || len(claim.Award.Counts) != len(myth.A("rewardCount")) {
		t.Fatal(claim, err)
	}
	if _, err := e.PloyEconomyClaim(r, 123100); err == nil {
		t.Fatal("double claim")
	}
	now += 180000
	states, err = e.PloyEconomyGetStates(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		if s.Tid == 123100 && (s.UseCount != 1 || s.NextRecoverTime != now+180000) {
			t.Fatal("first recovery", s)
		}
	}
	now += 999999
	states, err = e.PloyEconomyGetStates(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		if s.UseCount != 3 || s.NextRecoverTime != 0 {
			t.Fatal("offline recovery cap", s)
		}
	}
	r.Set(Key(2004, 990), 1)
	r.Set(Key(5074, 100001), 1)
	r.Set(Key(13005, 100001), 1000000000)
	if err := e.MarketStock(r, 100001, []int64{1, 2, 3}, []int64{1, 1, 1}); err != nil {
		t.Fatal(err)
	}
	price := state(r)["market:price:10000101"]
	now += e.Config.Get("Market", 100001).N("time")
	before = Get(r, Key(13005, 100011))
	use, err = e.PloyEconomyUse(r, 123101)
	if err != nil || Get(r, Key(2074, 10000101)) != 0 || Get(r, Key(13005, 100011))-before != price*2 || Get(r, Key(4074, 100001)) != price || Get(r, Key(6074, 100001)) != 3 {
		t.Fatal("instant market actual stock/income", use, err)
	}
	if _, err := e.MarketAward(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100011))-before != price*3 {
		t.Fatal("market reward claimed twice")
	}
	if _, err := e.MarketAward(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100011))-before != price*3 {
		t.Fatal("market pending sales replayed")
	}
	if _, err := e.PloyEconomyUse(r, 123101); err == nil {
		t.Fatal("empty stock burned charge")
	}
}
func TestPloyEconomyAtomicConcurrentUseClaimRollbackReopen(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1800000000, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	account := fmt.Sprintf("ploy-economy-%d", time.Now().UnixNano())
	initial := func() *storage.Role {
		r := ployEconomyTestRole()
		r.ID = time.Now().UnixNano() % 1000000000000
		r.Account = account
		return r
	}
	if _, err := a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(3012, 1)
		r.Set(5012, e.Sec()+500000)
		if _, err := e.PloyEconomyGetStates(r); err != nil {
			return err
		}
		all, _ := ployEconomyRead(r)
		all[123100].UseCount = 1
		all[123100].NextRecoverTime = e.Sec() + 180000
		all[123100].MythProgress = 2
		return writePrivate(r, PloyEconomyKey, all)
	}); err != nil {
		t.Fatal(err)
	}
	run := func(fn func(*storage.Role) error) {
		t.Helper()
		var wg sync.WaitGroup
		out := make(chan error, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				s := a
				if i%2 == 1 {
					s = b
				}
				_, err := s.Transaction(account, initial, fn)
				out <- err
			}(i)
		}
		wg.Wait()
		close(out)
		ok := 0
		for err := range out {
			if err == nil {
				ok++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if ok != 1 {
			t.Fatal("non-atomic duplicate economic action", ok)
		}
	}
	run(func(r *storage.Role) error { _, err := e.PloyEconomyUse(r, 123100); return err })
	run(func(r *storage.Role) error { _, err := e.PloyEconomyClaim(r, 123100); return err })
	committed, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(committed)
	sentinel := errors.New("injected economic transaction failure")
	_, err = a.Transaction(account, initial, func(r *storage.Role) error {
		r.Set(Key(16122, 123100), 2)
		if _, err := e.PloyEconomyGetStates(r); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	reopened, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(reopened)
	if string(before) != string(after) {
		t.Fatal("economic rollback/reopen lost committed charge or reward")
	}
	all, err := ployEconomyRead(reopened)
	if err != nil || all[123100].UseCount != 0 || all[123100].PendingRewardCount != 0 || Get(reopened, 5012) != e.Sec()+500000-27000 {
		t.Fatal(all, err)
	}
}
