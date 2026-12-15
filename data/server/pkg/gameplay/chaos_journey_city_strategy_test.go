package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyCityStrategyDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	p := fmt.Sprintf("chaos-attack-%d", time.Now().UnixNano())
	world := p + "-world"
	accounts := []string{p + "-one", p + "-two", p + "-target"}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		initial[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(710000+i)+time.Now().UnixNano()%1000000000000, account)
			r.Set(Key(2004, 8022), 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(2022, 102001), 300)
			r.Set(Key(13005, 101000), 10000)
			r.Set(Key(13005, 176083), 2)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(initial, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	guilds := map[string]int64{}
	baseline := int64(0)
	must(tx(a, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			r := rs[account]
			_, err := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": fmt.Sprintf("攻城%d盟", i), "declare": "隔离测试", "flag": 1, "randAdd": true})
			if err != nil {
				return err
			}
			guilds[account] = Get(r, 1052)
		}
		baseline = Get(rs[accounts[0]], Key(13005, 101000))
		_, err := e.ChaosJourneyCityList(rs[world], rs[accounts[0]], 818, 1, 1)
		return err
	}))
	attack := func(s *storage.Store, account string, target int64, abort bool) error {
		return tx(s, func(rs map[string]*storage.Role) error {
			v, err := e.ChaosCityStrategy(rs[world], rs[account], rs, 818, target)
			if err != nil {
				return err
			}
			m := v.(map[string]any)
			if m["totalDamage"] != "1000" || m["totalKillSoldier"] != int64(1) || m["targetList"].([]map[string]any)[0]["targetCurHp"] != "0" {
				return fmt.Errorf("bad battle result %v", m)
			}
			if abort {
				return errors.New("injected rollback")
			}
			return nil
		})
	}
	target := guilds[accounts[2]]
	sentinel := errors.New("horizontal rollback")
	if err := tx(a, func(rs map[string]*storage.Role) error {
		v, err := e.ChaosCityStrategy(rs[world], rs[accounts[0]], rs, 818, 0)
		if err != nil {
			return err
		}
		m := v.(map[string]any)
		if m["totalDamage"] != "2000" || m["totalKillSoldier"] != int64(2) || len(m["targetList"].([]map[string]any)) != 2 {
			return fmt.Errorf("horizontal not actual two targets")
		}
		notice := e.ChaosStrategyNotice(world, m)
		v, err = notice.ForRole(rs[world], rs[accounts[1]])
		if err != nil || v == nil {
			return fmt.Errorf("actual peer push %v", err)
		}
		return sentinel
	}); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}

	// Isolated transaction fixtures exercise refusal/system-error boundaries;
	// all setup changes below are deliberately rolled back with the attempt.
	for _, mode := range []string{"food", "formation", "hp", "contribution", "identity"} {
		er := tx(a, func(rs map[string]*storage.Role) error {
			r := rs[accounts[0]]
			before := Get(r, Key(13005, 101000))
			switch mode {
			case "food":
				r.Set(Key(13005, 176083), 0)
			case "formation":
				r.Set(Key(1024, 1), 0)
			case "hp", "identity":
				book, err := readPrivate[*ChaosCityStateBook](rs[world], chaosCityStateKey)
				if err != nil {
					return err
				}
				if mode == "hp" {
					book.Cities[target].Damage = -1
				} else {
					book.Cities[target].Union = target + 999
				}
				if err = writePrivate(rs[world], chaosCityStateKey, book); err != nil {
					return err
				}
			case "contribution":
				if err := writePrivate(rs[world], chaosCityBattleKey, &ChaosCityBattleBook{Period: period, Contributions: map[int64]map[int64]int64{guilds[accounts[0]]: {r.ID: -1}}}); err != nil {
					return err
				}
			}
			food := Get(r, Key(13005, 176083))
			_, err := e.ChaosCityStrategy(rs[world], r, rs, 818, target)
			if err == nil {
				t.Errorf("%s accepted", mode)
			}
			if (mode == "hp" || mode == "identity" || mode == "contribution") && IsRefusal(err) {
				t.Errorf("%s corruption hidden as refusal", mode)
			}
			if Get(r, Key(13005, 101000)) != before || Get(r, Key(13005, 176083)) != food {
				t.Errorf("%s changed assets", mode)
			}
			return errors.New("boundary fixture rollback")
		})
		if er == nil {
			t.Fatal("boundary fixture committed")
		}
	}
	if err := attack(a, accounts[0], target, true); err == nil || IsRefusal(err) {
		t.Fatalf("rollback did not reach mutation: %v", err)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		hp, err := readPrivate[*ChaosCityStateBook](rs[world], chaosCityStateKey)
		if err != nil {
			return err
		}
		h, err := readPrivate[*ChaosCityBattleBook](rs[world], chaosCityBattleKey)
		if err != nil {
			return err
		}
		if hp.Cities[target].Damage != 0 || h != nil || Get(rs[accounts[0]], Key(13005, 176083)) != 2 || Get(rs[accounts[0]], Key(13005, 101000)) != baseline {
			return fmt.Errorf("rollback leaked")
		}
		return nil
	}))
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 != 0 {
				s = b
			}
			err := attack(s, accounts[i%2], target, false)
			if err == nil {
				wins.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("last guard duplicated", wins.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		hp, err := readPrivate[*ChaosCityStateBook](rs[world], chaosCityStateKey)
		if err != nil {
			return err
		}
		h, err := readPrivate[*ChaosCityBattleBook](rs[world], chaosCityBattleKey)
		if err != nil {
			return err
		}
		jade, food, contrib := int64(0), int64(0), int64(0)
		for _, account := range accounts[:2] {
			jade += Get(rs[account], Key(13005, 101000))
			food += Get(rs[account], Key(13005, 176083))
			contrib += h.Contributions[guilds[account]][rs[account].ID]
		}
		if hp.Cities[target].Damage != 1000 || len(h.Hits) != 1 || jade != baseline*2+1 || food != 3 || contrib != 1000 {
			return fmt.Errorf("reopen mismatch hp=%d reports=%d jade=%d food=%d contribution=%d", hp.Cities[target].Damage, len(h.Hits), jade, food, contrib)
		}
		return nil
	}))
	// A frozen city's persisted guards survive dissolution; a dissolved attacker
	// loses qualification. This cannot manufacture a new guild or a new city.
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, err := e.UnionCommand(rs[world], rs, rs[accounts[2]], "leave", map[string]any{})
		return err
	}))
	if err := attack(c, accounts[2], guilds[accounts[0]], false); !IsRefusal(err) {
		t.Fatal("dissolved actor accepted", err)
	}
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, err := e.UnionCommand(rs[world], rs, rs[accounts[1]], "leave", map[string]any{})
		return err
	}))
	// Advance only test engine beyond join cooldown, not any system clock.
	now += 3600 * 24
	must(tx(c, func(rs map[string]*storage.Role) error {
		_, err := e.UnionCommand(rs[world], rs, rs[accounts[1]], "randomJoin", map[string]any{"unionId": guilds[accounts[0]]})
		return err
	}))
	if err := attack(c, accounts[1], target, false); !IsRefusal(err) {
		t.Fatal("moved actor accepted", err)
	}
	// Corrupt history errors instead of silently resetting. Abort test corruption.
	er := tx(c, func(rs map[string]*storage.Role) error {
		rs[world].Data[chaosCityBattleKey] = []byte("bad")
		_, err := e.ChaosCityStrategy(rs[world], rs[accounts[0]], rs, 818, guilds[accounts[1]])
		if err == nil || IsRefusal(err) {
			t.Errorf("corruption not detected: %v", err)
			return errors.New("corrupt test failed")
		}
		return errors.New("test corruption rollback")
	})
	if er == nil {
		t.Fatal("corruption escaped rollback")
	}
	// New period rebuilds only actual current guilds; departed target is absent.
	now = period + 7*86400 + 2*86400
	if err := attack(c, accounts[0], target, false); !IsRefusal(err) {
		t.Fatal("old target survived new period", err)
	}
	now = period + 7*86400 + 100
	if err := attack(c, accounts[0], target, false); !IsRefusal(err) {
		t.Fatal("preparation accepted", err)
	}
}

func TestChaosJourneyCityStrategyHorizontal(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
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
	p := fmt.Sprintf("chaos-attack-%d", time.Now().UnixNano())
	world := p + "-world"
	accounts := []string{p + "-one", p + "-two", p + "-target"}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		initial[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(710000+i)+time.Now().UnixNano()%1000000000000, account)
			r.Set(Key(2004, 8022), 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(2022, 102001), 300)
			r.Set(Key(13005, 101000), 10000)
			r.Set(Key(13005, 176083), 2)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(initial, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	guilds := map[string]int64{}
	baseline := int64(0)
	must(tx(a, func(rs map[string]*storage.Role) error {
		for i, account := range accounts {
			r := rs[account]
			_, err := e.UnionCommand(rs[world], rs, r, "create", map[string]any{"name": fmt.Sprintf("攻城%d盟", i), "declare": "隔离测试", "flag": 1, "randAdd": true})
			if err != nil {
				return err
			}
			guilds[account] = Get(r, 1052)
		}
		baseline = Get(rs[accounts[0]], Key(13005, 101000))
		_, err := e.ChaosJourneyCityList(rs[world], rs[accounts[0]], 818, 1, 1)
		return err
	}))
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db := a
			if i%2 != 0 {
				db = b
			}
			err := tx(db, func(rs map[string]*storage.Role) error {
				v, err := e.ChaosCityStrategy(rs[world], rs[accounts[0]], rs, 818, 0)
				if err != nil {
					return err
				}
				m := v.(map[string]any)
				if m["totalDamage"] != "2000" || m["totalKillSoldier"] != int64(2) || len(m["targetList"].([]map[string]any)) != 2 {
					return fmt.Errorf("horizontal result mismatch")
				}
				return nil
			})
			if err == nil {
				wins.Add(1)
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("horizontal replay", wins.Load())
	}
	c := open()
	defer c.Close()
	must(tx(c, func(rs map[string]*storage.Role) error {
		actor := rs[accounts[0]]
		book, err := readPrivate[*ChaosCityBattleBook](rs[world], chaosCityBattleKey)
		if err != nil {
			return err
		}
		cities, err := readPrivate[*ChaosCityStateBook](rs[world], chaosCityStateKey)
		if err != nil {
			return err
		}
		if Get(actor, Key(13005, 176083)) != 1 || Get(actor, Key(13005, 101000)) != baseline+2 || book.Contributions[guilds[accounts[0]]][actor.ID] != 2000 || len(book.Hits) != 2 {
			return fmt.Errorf("horizontal durable awards mismatch")
		}
		for _, account := range accounts[1:] {
			if cities.Cities[guilds[account]].Damage != 1000 {
				return fmt.Errorf("partial target commit")
			}
		}
		return nil
	}))
}
