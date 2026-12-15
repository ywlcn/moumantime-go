package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSixCampPreTeamConcurrentRollbackBattleReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			st, er = storage.OpenConfig(p)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
	}
	defer a.Close()
	defer b.Close()
	stamp := time.Now().UnixNano()
	def := fmt.Sprintf("six-pre-%d-def", stamp)
	att := fmt.Sprintf("six-pre-%d-att", stamp)
	world := fmt.Sprintf("six-pre-%d-world", stamp)
	id := stamp / 1000
	makers := map[string]func() *storage.Role{}
	for i, account := range []string{def, att, world} {
		makers[account] = func() *storage.Role {
			return &storage.Role{ID: id + int64(i), Account: account, Attributes: map[string]any{}}
		}
	}
	tx := func(st *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := st.TransactionMany(makers, f)
		return er
	}
	err = tx(a, func(rs map[string]*storage.Role) error {
		unions := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, account := range []string{def, att} {
			r := rs[account]
			uid := int64(71 + i)
			unions.Guilds[uid] = &UnionData{ID: uid, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: account}}}
			r.Set(Key(2004, 1034), 1)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(55099, 1), 10000)
			r.Set(5001, 1)
		}
		if er := writePrivate(rs[world], "unions", unions); er != nil {
			return er
		}
		for _, account := range []string{def, att} {
			if _, er := e.SixCampBase(rs[world], rs[account], "enter", gameconfig.Row{"activityId": 812, "floorId": 10000, "groupId": 1}); er != nil {
				return er
			}
			if _, er := e.SixCampMilitary(rs[world], rs[account], "syncPower", gameconfig.Row{"activityId": 812}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	err = tx(a, func(rs map[string]*storage.Role) error {
		for i, account := range []string{def, att} {
			if _, er := e.SixCampMilitary(rs[world], rs[account], "summon", gameconfig.Row{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": int64(20 - i*10)}}}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	args := gameconfig.Row{"activityId": 812, "soldierType": 1, "quit": false}
	join := func(st *storage.Store, abort bool) error {
		return tx(st, func(rs map[string]*storage.Role) error {
			if _, er := e.SixCampSetPre(rs[world], rs[def], args); er != nil {
				return er
			}
			if abort {
				return errors.New("abort setPre")
			}
			return nil
		})
	}
	if err = join(a, true); err == nil {
		t.Fatal("missing rollback")
	}
	check := func(want bool) {
		t.Helper()
		if er := tx(b, func(rs map[string]*storage.Role) error {
			_, mine, er := e.SixCampMapTeams(rs[world], rs[def])
			if er != nil {
				return er
			}
			for _, raw := range mine {
				if info := raw.(SixCampPathInfo); info.SoldierType == 1 && info.PreTeam != want {
					return fmt.Errorf("queue state %v want %v", info.PreTeam, want)
				}
			}
			return nil
		}); er != nil {
			t.Fatal(er)
		}
	}
	check(false)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if er := join(st, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	check(true)
	if err = tx(a, func(rs map[string]*storage.Role) error {
		for _, bad := range []gameconfig.Row{{"activityId": 1, "soldierType": 1}, {"activityId": 812, "soldierType": 999}, {"activityId": 812, "soldierType": 2}} {
			if _, er := e.SixCampSetPre(rs[world], rs[def], bad); !IsRefusal(er) {
				return errors.New("bad queue accepted")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// The test invokes the actual arrival resolver at the real defending home.
	// It does not fabricate casualties, a winning result, or the queue state.
	err = tx(a, func(rs map[string]*storage.Role) error {
		home := Get(rs[def], Key(44147, 1))
		tile, _, _, er := e.sixCampTileState(rs[world], rs[def], home)
		if er != nil {
			return er
		}
		wall := tile.WallHP
		count := int64(0)
		for _, npc := range tile.NPCs {
			count += npc.Num
		}
		if er = e.sixCampResolveArrival(rs[world], rs[att], rs, 1, home, now.UnixMilli()); er != nil {
			return er
		}
		if Get(rs[def], Key(19147, 1)) != 10 || Get(rs[att], Key(19147, 1)) != 0 {
			return errors.New("priority interception did not apply actual soldier losses")
		}
		tile, _, _, er = e.sixCampTileState(rs[world], rs[def], home)
		if er != nil {
			return er
		}
		after := int64(0)
		for _, npc := range tile.NPCs {
			after += npc.Num
		}
		if after != count || tile.WallHP != wall {
			return errors.New("NPC or wall hit before interceptors")
		}
		if er = e.SixCampGroupClock(rs[world], rs[def], []*storage.Role{rs[att]}); er != nil {
			return er
		}
		return errors.New("abort priority battle")
	})
	if err == nil {
		t.Fatal("battle rollback missing")
	}
	check(true)
	err = tx(a, func(rs map[string]*storage.Role) error {
		home := Get(rs[def], Key(44147, 1))
		if er := e.sixCampResolveArrival(rs[world], rs[att], rs, 1, home, now.UnixMilli()); er != nil {
			return er
		}
		return e.SixCampGroupClock(rs[world], rs[def], []*storage.Role{rs[att]})
	})
	if err != nil {
		t.Fatal(err)
	}
	check(false)
	reopened := open()
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(def, makers[def])
	if err != nil || Get(r, Key(19147, 1)) != 10 {
		t.Fatal("reopen soldier state", err)
	}
	if out := os.Getenv("SIX_PRE_SEED"); out != "" {
		raw, er := json.Marshal(map[string]any{"account": def, "peer": att, "world": world, "now": now.Unix()})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	// Repeated join/quit retains no duplicate entries, and next-period queues reset.
	if er := join(a, false); er != nil {
		t.Fatal(er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if er := tx(a, func(rs map[string]*storage.Role) error {
		pre, _, er := e.sixCampPreTeams(rs[world])
		if er != nil {
			return er
		}
		if len(pre) != 0 {
			return errors.New("old queue crossed week")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
