package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestHouseShopNpcCombinationPersistence(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, err := storage.New(dir)
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer s.Close()
	account := fmt.Sprintf("house_combo_%d", time.Now().UnixNano())
	init := func() *storage.Role {
		r := &storage.Role{ID: now.UnixNano() % 1000000, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 6120), 1)
		r.Set(Key(18300, 1), 1)
		r.Set(Key(13005, 101000), 2000000)
		return r
	}
	change := func(fn func(*storage.Role) error) *storage.Role {
		r, err := s.Transaction(account, init, fn)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := change(func(r *storage.Role) error { e.HouseDaily(r); return nil })
	if Get(r, Key(6300, 1)) == 0 {
		t.Fatal("empty stock")
	}
	id := Get(r, Key(6300, 1))
	piece := cfg.Get("HouseItem", id).N("piece")
	r = change(func(r *storage.Role) error { _, err := e.HouseShopBuy(r, 1); return err })
	balance := Get(r, Key(13005, 101000))
	pieces := Get(r, Key(13005, piece))
	if pieces <= 0 {
		t.Fatal("purchase did not grant pieces")
	}
	if _, err = s.Transaction(account, init, func(r *storage.Role) error { _, err := e.HouseShopBuy(r, 1); return err }); err == nil {
		t.Fatal("duplicate purchase")
	}
	r = change(func(r *storage.Role) error { _, err := e.HouseNpcAward(r, 1); return err })
	ticket := cfg.Get("HouseChapter", 1).N("cost_item")
	ticketCount := Get(r, Key(13005, ticket))
	r = change(func(r *storage.Role) error { _, err := e.HouseNpcAward(r, 1); return err })
	if Get(r, Key(13005, ticket)) != ticketCount {
		t.Fatal("duplicate NPC reward")
	}
	s2 := open()
	defer s2.Close()
	r, err = s2.Transaction(account, init, func(r *storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != balance || Get(r, Key(13005, piece)) != pieces || Get(r, Key(10300, 1)) != 0 {
		t.Fatal("reopen lost transaction")
	}
	r = change(func(r *storage.Role) error {
		for i := 0; i < 10; i++ {
			if _, err := e.HouseShopRefresh(r); err != nil {
				return err
			}
		}
		return nil
	})
	if _, err = s.Transaction(account, init, func(r *storage.Role) error { _, err := e.HouseShopRefresh(r); return err }); err == nil {
		t.Fatal("refresh limit ignored")
	}
	now = now.Add(24 * time.Hour)
	r = change(func(r *storage.Role) error { e.HouseDaily(r); r.Set(Key(1167, 103), 1); return nil })
	if Get(r, 5300) != 0 || Get(r, Key(10300, 1)) != 1 {
		t.Fatal("daily reset failed")
	}
	skills := e.combinationCombatSkills(r)
	loaded, loadErr := s2.LoadOrCreate(account, init)
	if loadErr != nil || Get(loaded, Key(1167, 103)) != 1 {
		t.Fatal("combination cache/reopen mismatch", loadErr)
	}
	if len(skills) != 1 || skills[0].Tid != 80000 || skills[0].Level != 1 {
		t.Fatalf("skills %+v", skills)
	}
	// Force only this test's probability to demonstrate the extra report action.
	cfg.Get("FightSkill", 80000)["probability"] = int64(1000)
	g, err := e.combatGiant(r, 102095, 1)
	if err != nil {
		t.Fatal(err)
	}
	g.HP, g.MaxHP, g.Attack, g.Skill, g.Level = 100000, 100000, 1000, 1, 1
	team := battle.Team{HP: 100000, Attack: 1000, Giants: []battle.Giant{g}}
	own := team
	own.Skills = skills
	result, err := battle.Run(cfg, own, team, 7)
	if err != nil {
		t.Fatal(err)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(result.Report), &report); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range report.Items {
		if len(item) >= 5 && gameconfig.Number(item[0]) == 1 && gameconfig.Number(item[3]) == 80000 {
			found = true
		}
	}
	if !found || len(report.Fighters[0].Skills) != 1 {
		t.Fatal("extra skill absent from report")
	}
	if path := os.Getenv("SHIGUANG_COMBO_REPORT"); path != "" {
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
