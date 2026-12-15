package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWarOrdersActualPVPReserveAndConcurrency(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC).Unix()
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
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
	prefix := fmt.Sprintf("war-orders-%d", time.Now().UnixNano())
	world := prefix + "w"
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return &storage.Role{ID: 1, Account: world, Attributes: map[string]any{}} }}
	names := []string{}
	for i := 0; i < 10; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, acc)
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: time.Now().UnixNano()%1000000000000 + int64(i), Account: acc, Attributes: map[string]any{}}
		}
	}
	actor, enemy := names[0], names[5]
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for g := int64(1); g <= 2; g++ {
			u.Guilds[g] = &UnionData{ID: g, Level: 5, Leader: rs[names[(g-1)*5]].ID, Members: map[int64]UnionMember{}, WarCommand: &WarCommandState{Commanders: map[int64]bool{rs[names[(g-1)*5]].ID: true}}}
		}
		for i, acc := range names {
			r := rs[acc]
			g := int64(i/5 + 1)
			u.Guilds[g].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
			r.Set(1052, g)
			r.Set(3061, now-8*86400)
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2021, 1), 101)
			if g == 2 {
				r.Set(21041, 2022)
				r.Set(25041, 2022)
				r.Set(71041, 2)
			}
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
			if i == 0 {
				r.Set(Key(90041, 1), Get(r, Key(37041, 1)))
			}
			if i == 5 {
				r.Set(Key(90041, 1), 100)
				r.Set(79041, 300)
			}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		return writePrivate(rs[world], "war:territory", &WarTerritory{Cities: map[int64]*WarCityBattle{2001: {City: 2001, Round: 2, Owner: 1, FirstOwner: 1, NPC: map[int64]int64{}}, 2022: {City: 2022, Round: 2, Owner: 2, FirstOwner: 2, NPC: map[int64]int64{}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	seq := int64(1)
	nonce := fmt.Sprintf("%016x%032x", now, 9)
	declare := gameconfig.Row{"startCity": int64(2001), "targetCity": int64(2022)}
	call := func(st *storage.Store, op string, args gameconfig.Row) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.LimitedReceipt(rs[actor], nonce, seq, "war."+op, args, func(clone *storage.Role) (any, error) {
				view := map[string]*storage.Role{}
				for k, v := range rs {
					view[k] = v
				}
				view[actor] = clone
				return e.WarOrderCommand(rs[world], clone, view, op, args)
			})
			return er
		})
		return er
	}
	if err = call(a, "declare", declare); err != nil {
		t.Fatal(err)
	}
	if err = call(b, "declare", declare); err != nil {
		t.Fatal(err)
	}
	r, _ := a.LoadOrCreate(actor, makers[actor])
	if Get(r, Key(31041, 2022)) != 2001 {
		t.Fatal("predeclare not projected")
	}
	quota := Get(r, 16041)
	seq++
	if err = call(a, "cancelPreDeclare", gameconfig.Row{"cityTid": 2022}); err != nil {
		t.Fatal(err)
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	if Get(r, 16041) != quota+1 || Get(r, Key(31041, 2022)) != 0 {
		t.Fatal("cancel refund")
	}
	now += 4 * 3600
	seq++
	if err = call(a, "declare", declare); err != nil {
		t.Fatal(err)
	}
	seq++
	if err = call(a, "autoFight", gameconfig.Row{"soldierType": int64(1), "autoFight": true}); err != nil {
		t.Fatal(err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.WarOrderCommand(rs[world], rs[enemy], rs, "autoDefend", gameconfig.Row{"soldierType": int64(1), "autoDefend": true}); er != nil {
			return er
		}
		_, er := e.WarAssaultDispatch(rs[world], rs[actor], rs, gameconfig.Row{"soldierType": int64(1), "pathList": []any{int64(2001), int64(2022)}})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	worldBefore, _ := a.LoadOrCreate(world, makers[world])
	orders, _ := readWarOrders(worldBefore)
	now = orders.Orders[warOrderKey(1, 2022)].Fight
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[enemy]
		r.Set(76041, 0)
		r.Set(77041, now)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarAssaultSettle(rs[world], rs[actor], rs) })
			if er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = a.LoadOrCreate(enemy, makers[enemy])
	if Get(r, 79041) != 0 || Get(r, Key(90041, 1)) != 360 {
		t.Fatalf("reserve/death repeated: bonus=%d soldiers=%d", Get(r, 79041), Get(r, Key(90041, 1)))
	}
	records, _ := readPrivate[[]WarPersonalRecord](r, "war:records")
	if len(records) != 1 || records[0].Win {
		t.Fatal("real defender loss record", records)
	}
	winnerRole, _ := a.LoadOrCreate(actor, makers[actor])
	streak, er := warReadKillStreak(world, winnerRole)
	if er != nil || streak.Count != 1 {
		t.Fatalf("concurrent siege streak %+v %v", streak, er)
	}
	loserStreak, er := warReadKillStreak(world, r)
	if er != nil || loserStreak.Count != 0 {
		t.Fatalf("loser streak %+v %v", loserStreak, er)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.WarOrderCommand(rs[world], rs[enemy], rs, "autoDefend", gameconfig.Row{"soldierType": int64(1), "autoDefend": false})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now += cfg.Constants.N("WAR_MOVE_DURATION")
	beforeRole, _ := a.LoadOrCreate(actor, makers[actor])
	beforeWorld, _ := a.LoadOrCreate(world, makers[world])
	preR, _ := json.Marshal(beforeRole)
	preW, _ := json.Marshal(beforeWorld)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.WarAssaultSettle(rs[world], rs[actor], rs); er != nil {
			return er
		}
		return fmt.Errorf("injected rollback")
	})
	if err == nil {
		t.Fatal("missing rollback")
	}
	afterRole, _ := b.LoadOrCreate(actor, makers[actor])
	afterWorld, _ := b.LoadOrCreate(world, makers[world])
	postR, _ := json.Marshal(afterRole)
	postW, _ := json.Marshal(afterWorld)
	if string(preR) != string(postR) || string(preW) != string(postW) {
		t.Fatal("rollback leaked capture")
	}
	_, err = b.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarAssaultSettle(rs[world], rs[actor], rs) })
	if err != nil {
		t.Fatal(err)
	}
	afterWorld, _ = b.LoadOrCreate(world, makers[world])
	territory, _ := readWarTerritory(afterWorld)
	if territory.Cities[2022].Owner != 1 || territory.Cities[2022].FirstOwner != 2 {
		t.Fatal("actual capture/first-owner")
	}
	// Auto attack reuses a real failed assault's path only after real return-home.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		armies, er := readWarAssaults(r)
		if er != nil {
			return er
		}
		old := armies[1]
		old.Won = false
		old.Finished = true
		r.Set(Key(89041, 1), 0)
		r.Set(Key(90041, 1), 0)
		r.Set(76041, 0)
		r.Set(77041, now)
		r.Set(79041, Get(r, Key(37041, 1)))
		w, er := readWarTerritory(rs[world])
		if er != nil {
			return er
		}
		w.Cities[2022].Owner = 2
		if er = writePrivate(rs[world], "war:territory", w); er != nil {
			return er
		}
		if er = writePrivate(r, "war:assault", armies); er != nil {
			return er
		}
		return e.WarAutoDeploy(rs[world], r, rs)
	})
	if err != nil {
		t.Fatal(err)
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	if Get(r, Key(89041, 1)) != 1 || Get(r, 79041) != 0 {
		t.Fatal("auto attack did not consume reserves and redeploy")
	}
}
