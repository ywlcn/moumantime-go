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

func TestWarRankSettlementAtomicClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC).Unix()
	now := start + 86400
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
	prefix := fmt.Sprintf("war-rank-%d", time.Now().UnixNano())
	world, actor := prefix+"w", prefix+"a"
	makers := map[string]func() *storage.Role{}
	for i, acc := range []string{world, actor, prefix + "b", prefix + "c", prefix + "d", prefix + "e"} {
		makers[acc] = func() *storage.Role {
			return &storage.Role{ID: int64(i+1) + time.Now().UnixNano()%1000000000000, Account: acc, Attributes: map[string]any{}}
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Level: 5, Leader: rs[actor].ID, Members: map[int64]UnionMember{}}}}
		for acc, r := range rs {
			if acc == world {
				continue
			}
			u.Guilds[1].Members[r.ID] = UnionMember{ID: r.ID, Account: acc, Job: 4, Joined: start}
			r.Set(1052, 1)
			r.Set(3061, start)
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2021, 1), 101)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		if er := writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		if er := e.WarWorldClockSync(rs[world], rs); er != nil {
			return er
		}
		city := cfg.Get("WarMap", 1).N("center_city")
		c := &WarCityBattle{City: city, Round: 1}
		if er := warSetCityOwner(c, 1, now); er != nil {
			return er
		}
		// Exercise the same durable record producer used after real siege resolution.
		// Battle outcome is a fixture here; combat resolution has its own orders tests.
		npc := int64(0)
		for _, v := range cfg.Tables["WarSoldierNpc"] {
			if len(v.A("soldier_tid_list")) > 0 {
				npc = v.N("tid")
				break
			}
		}
		assault := &WarAssault{ID: 1, End: now, Kind: 1, UnionID: 1, City: city, Round: 1, Stats: WarSoldierStats{Soldier: 101, Power: 1000, Count: 100}}
		if er := e.warRecordFight(rs[actor], assault, c, npc, 100, 1, 10, 100, true); er != nil {
			return er
		}
		if len(c.RankEvents) != 1 || c.RankEvents[0].Score != 1 {
			return fmt.Errorf("missing actual record ledger")
		}
		// Legacy combat aggregates do not become dated score evidence.
		c.Combatants[1][rs[prefix+"b"].ID] = &WarCityContribution{Score: 999999}
		return writePrivate(rs[world], "war:territory", &WarTerritory{Cities: map[int64]*WarCityBattle{city: c}})
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", now, 8)
	seq := int64(1)
	tid := int64(2101)
	call := func(st *storage.Store, fail bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.LimitedReceipt(rs[actor], nonce, seq, "war.rank", gameconfig.Row{"tid": tid}, func(c *storage.Role) (any, error) { return e.WarRankClaim(rs[world], c, rs, tid) })
			if x != nil {
				return x
			}
			if fail {
				return fmt.Errorf("injected transaction rollback")
			}
			return nil
		})
		return out, er
	}
	if _, err = call(a, false); err == nil {
		t.Fatal("early award")
	}
	now = start + 2*86400
	if _, err = call(a, true); err == nil {
		t.Fatal("rollback not injected")
	}
	rs, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if Get(rs[actor], Key(13005, 110365)) != 0 {
			return fmt.Errorf("rollback granted")
		}
		st, er := readWarRankState(rs[world])
		if er != nil {
			return er
		}
		if len(st.Settlements) != 0 {
			return fmt.Errorf("rollback froze settlement")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = rs
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			_, er := call(st, false)
			errs <- er
		}(i)
	}
	wg.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	seq++
	if _, err = call(b, false); err == nil {
		t.Fatal("new request double claim")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if Get(rs[actor], Key(13005, 110365)) != 300000 {
			return fmt.Errorf("rank duplicated")
		}
		r, er := e.WarRankView(rs[world], rs[actor], 2101, 10)
		if er != nil {
			return er
		}
		if r.MyRank != 1 || r.MyValue != 1 {
			return fmt.Errorf("rank %+v", r)
		}
		if Get(rs[prefix+"b"], Key(2042, 2111)) != 0 {
			return fmt.Errorf("legacy score rewarded")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = start + 6*86400
	for _, kind := range []int64{2111, 0} {
		tid = kind
		seq++
		if _, err = call(a, false); err != nil {
			t.Fatal(kind, err)
		}
		seq++
		if _, err = call(b, false); err == nil {
			t.Fatal("duplicate claim", kind)
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		if Get(r, Key(13005, 110365)) != 700000 || Get(r, 4042) != 1 || Get(r, Key(2042, 2111)) != 2 {
			return fmt.Errorf("final claims mismatch")
		}
		st, er := readWarRankState(rs[world])
		if er != nil {
			return er
		}
		if st.Settlements["1:2111"].Members[rs[prefix+"b"].ID] != nil {
			return fmt.Errorf("legacy aggregate fabricated rank")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Same live clock next round: old claimed snapshot stays immutable.
	now = start + 8*86400
	tid = 0
	seq++
	if _, err = call(b, false); err == nil {
		t.Fatal("rollover replay")
	}
}
