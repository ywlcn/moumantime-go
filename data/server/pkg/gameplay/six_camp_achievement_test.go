package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampAchievementActualEarnedMerit(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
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
	account := fmt.Sprintf("six-achievement-%d", time.Now().UnixNano())
	world := account + "-world"
	id := time.Now().UnixNano() / 1000
	makers := map[string]func() *storage.Role{account: func() *storage.Role {
		r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 1034), 1)
		r.Set(Key(2021, 1), 101)
		r.Set(Key(55099, 1), 25000000)
		r.Set(5001, 1)
		return r
	}, world: func() *storage.Role { return &storage.Role{ID: id + 1, Account: world, Attributes: map[string]any{}} }}
	transact := func(s *storage.Store, fn func(*storage.Role, *storage.Role) error) error {
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error { return fn(rs[world], rs[account]) })
		return er
	}
	entry := gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}
	var before int64
	var notice *SixCampTilePush
	err = transact(a, func(shared, actor *storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: id, Members: map[int64]UnionMember{id: {ID: id, Account: account}}}}}
		if er := writePrivate(shared, "unions", u); er != nil {
			return er
		}
		data, er := e.SixCampBase(shared, actor, "enter", entry)
		if er != nil {
			return er
		}
		if data.(map[string]any)["backHome"] != false {
			return errors.New("ordinary battle window advertised unification")
		}
		if _, er = e.SixCampBackHome(shared, actor, gameconfig.Row{"activityId": 812}); !IsRefusal(er) {
			return errors.New("premature demobilization accepted")
		}
		if _, er = e.SixCampMilitary(shared, actor, "syncPower", gameconfig.Row{"activityId": 812}); er != nil {
			return er
		}
		now = now.Add(70 * time.Hour)
		if _, er = e.SixCampMilitary(shared, actor, "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 4200}}}); er != nil {
			return er
		}
		notice, er = e.SixCampTileNotification(shared, actor, world)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	err = func() error {
		initial, er := a.LoadOrCreate(account, makers[account])
		if er != nil {
			return er
		}
		home := Get(initial, Key(44147, 1))
		seen := map[int64]bool{home: true}
		steps := 0
		move := func(from, to int64, path []int64) error {
			return transact(a, func(shared, actor *storage.Role) error {
				raw := []any{}
				for _, n := range path {
					raw = append(raw, n)
				}
				if _, er := e.SixCampMove(shared, actor, "move", gameconfig.Row{"activityId": 812, "soldierType": 1, "pathList": []any{from, to}, "homePathList": raw}); er != nil {
					return er
				}
				now = now.Add(time.Duration(e.sixCampStepMs(from, 0)+1) * time.Millisecond)
				steps++
				if er := e.SixCampGroupClock(shared, actor, nil); er != nil {
					return er
				}
				if Get(actor, Key(19147, 1)) <= 0 {
					return errors.New("army exhausted before actual unification")
				}
				return nil
			})
		}
		var visit func(int64, []int64) error
		visit = func(at int64, path []int64) error {
			for _, tile := range cfg.Tables["SixCampTile"] {
				next := tile.N("tid")
				if tile.N("mapType") != 1 || seen[next] || !sixCampNear(cfg.Get("SixCampTile", at), tile) {
					continue
				}
				seen[next] = true
				forward := append(append([]int64{}, path...), next)
				if er := move(at, next, forward); er != nil {
					return fmt.Errorf("forward %d -> %d: %w", at, next, er)
				}
				if er := visit(next, forward); er != nil {
					return er
				}
				if er := move(next, at, path); er != nil {
					return er
				}
			}
			return nil
		}
		if er := visit(home, []int64{home}); er != nil {
			return er
		}
		if len(seen) != 432 {
			return fmt.Errorf("map traversal incomplete %d", len(seen))
		}
		return transact(a, func(shared, actor *storage.Role) error {
			unified, er := e.SixCampHasUnifiedMap(shared, actor)
			if er != nil || !unified {
				return fmt.Errorf("actual all-city capture not unified %v", er)
			}
			entryData, er := e.SixCampBase(shared, actor, "enter", entry)
			if er != nil {
				return er
			}
			if entryData.(map[string]any)["backHome"] != true {
				return errors.New("unified enter false")
			}
			op, push, er := notice.Refresh(shared)
			if er != nil {
				return er
			}
			if op != 10230001 || push.(map[string]any)["backHome"] != true {
				return errors.New("delayed native map notification lacks real unification")
			}
			before = Get(actor, Key(19147, 1))
			if before <= 0 || before >= 4200 {
				return errors.New("capture did not cost soldiers")
			}
			if p := os.Getenv("SHIGUANG_SIX_CAMP_UNIFICATION_FIXTURE"); p != "" {
				raw, er := json.MarshalIndent(map[string]any{"push": push, "entry": entryData, "soldiers": before, "visited": len(seen), "steps": steps}, "", "  ")
				if er != nil {
					return er
				}
				if er = os.WriteFile(p, raw, 0600); er != nil {
					return er
				}
			}
			return nil
		})
	}()
	if err != nil {
		t.Fatal(err)
	}
	err = transact(a, func(shared, actor *storage.Role) error {
		if _, er := e.SixCampBackHome(shared, actor, gameconfig.Row{"activityId": 812}); er != nil {
			return er
		}
		return errors.New("abort unified demobilization")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			er := transact(s, func(shared, actor *storage.Role) error {
				_, er := e.SixCampBackHome(shared, actor, gameconfig.Row{"activityId": 812})
				return er
			})
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if er := transact(a, func(shared, actor *storage.Role) error {
		v, u, er := e.sixCampPrepare(shared)
		if er != nil {
			return er
		}
		camp, er := readPrivate[int64](shared, fmt.Sprintf("six-camp:unified:%d:%d", v.Period, v.Unions[u.ForRole(actor.ID).ID].Group))
		if er != nil || camp != 1 {
			return fmt.Errorf("unified terminal ledger missing %v", er)
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	if wins.Load() != 1 {
		t.Fatal("duplicate unification award", wins.Load())
	}
	c := open()
	defer c.Close()
	final, err := c.LoadOrCreate(account, makers[account])
	if err != nil || Get(final, Key(19147, 1)) != 0 || Get(final, Key(13005, 139002)) != 4200 {
		t.Fatal("unified score/soldier reopen mismatch", err, Get(final, Key(13005, 139002)), before)
	}
	ledger, er := e.sixCampScoreLedger(final)
	if er != nil || ledger.Score != 4200 {
		t.Fatal("actual battle/demobilize merit ledger mismatch", er, ledger)
	}
	hunt := func(st *storage.Store, count int64, abort bool) error {
		return transact(st, func(shared, actor *storage.Role) error {
			out, er := e.SixCampHunt(shared, actor, gameconfig.Row{"activityId": 812, "count": count})
			if er == nil && gameconfig.Number(out.(map[string]any)["gainScore"]) != count*10 {
				return errors.New("bad hunting score")
			}
			if er == nil && abort {
				return errors.New("rollback hunt")
			}
			return er
		})
	}
	if er = hunt(a, 42, false); !IsRefusal(er) {
		t.Fatal("before third preparation", er)
	}
	start, _, _ := e.activityPeriod()
	now = time.Unix(start+96*3600+10, 0)
	if er = hunt(a, 42, true); er == nil {
		t.Fatal("no rollback")
	}
	wins.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := hunt(st, 42, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate hunting", wins.Load())
	}
	reopened := open()
	defer reopened.Close()
	final, err = reopened.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	ledger, er = e.sixCampScoreLedger(final)
	if er != nil || ledger.Score != 4200 || Get(final, 36147) != 0 || Get(final, Key(13005, 139002)) != 4620 || Get(final, Key(16063, 8121260)) != 4620 {
		t.Fatal("ranked score or quota amplified", ledger, er)
	}
	if er = hunt(a, 1, false); !IsRefusal(er) {
		t.Fatal("spent quota regenerated", er)
	}
	detail, er := e.SixCampDetail(final, 812)
	if er != nil {
		t.Fatal(er)
	}

	claim := func(st *storage.Store, ids []int64, abort bool) error {
		return transact(st, func(shared, actor *storage.Role) error {
			_, er := e.ActivityClaim(actor, 812, ids)
			if er == nil && abort {
				return errors.New("rollback achievement")
			}
			return er
		})
	}
	jadeBefore := Get(final, Key(13005, 101000))
	if er = claim(a, []int64{12611, 12621}, false); !IsRefusal(er) {
		t.Fatal("same tier through different hero", er)
	}
	if er = claim(a, []int64{12611, 99999}, false); !IsRefusal(er) {
		t.Fatal("mixed invalid claims", er)
	}
	if er = claim(a, []int64{12611, 12612, 12613, 12614}, true); er == nil {
		t.Fatal("claim did not roll back")
	}
	check, er := b.LoadOrCreate(account, makers[account])
	if er != nil || Get(check, Key(13005, 101000)) != jadeBefore || len(check.Data["six-camp:achievements"]) > 0 {
		t.Fatal("partial achievement committed", er)
	}
	wins.Store(0)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := claim(st, []int64{12611, 12612, 12613}, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate achievement", wins.Load())
	}
	final, err = reopened.LoadOrCreate(account, makers[account])
	if err != nil || Get(final, Key(13005, 101000)) != jadeBefore+8 {
		t.Fatal("achievement balance reopen", err)
	}
	if er = claim(a, []int64{12621}, false); !IsRefusal(er) {
		t.Fatal("hero switch regrant", er)
	}
	detail, er = e.SixCampDetail(final, 812)
	if er != nil {
		t.Fatal(er)
	}
	if out := os.Getenv("SIX_ACHIEVEMENT_SEED"); out != "" {
		raw, er := json.Marshal(map[string]any{"account": account, "world": world, "id": id, "now": now.Unix(), "jade": Get(final, Key(13005, 101000)), "detail": detail})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

	if out := os.Getenv("SIX_HUNT_CORE_OUT"); out != "" {
		snapshot, er := final.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"detail": detail, "actor": snapshot, "rankedScore": ledger.Score})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, er = e.SixCampAchievementClaim(final, []int64{12614}); !IsRefusal(er) {
		t.Fatal("old merit claimed across week", er)
	}
	if _, er = e.sixCampHuntState(final); er != nil || Get(final, 36147) != 0 || Get(final, Key(16063, 8121260)) != 0 {
		t.Fatal("hunt quota crossed week", er)
	}
}
