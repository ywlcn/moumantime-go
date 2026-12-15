package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTerritoryTreasureTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	p, _, _ := e.activityPeriod()
	now = time.Unix(p+49*3600, 0)
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			s, er = storage.OpenConfig(f)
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
	stamp := time.Now().UnixNano()
	acc := fmt.Sprintf("territory-treasure-%d-actor", stamp)
	world := fmt.Sprintf("territory-treasure-%d-world", stamp)
	id := stamp / 1000
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, acc: func() *storage.Role {
		r := &storage.Role{ID: id, Account: acc, Attributes: map[string]any{}}
		r.Set(1061, 17)
		r.Set(Key(2004, 1022), 1)
		r.Set(Key(55099, 1), 100)
		r.Set(Key(1022, 102001), 1)
		r.Set(Key(13005, 101000), 10000)
		return r
	}}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Leader: id, Members: map[int64]UnionMember{id: {ID: id, Account: acc}}}}})
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	seq := int64(1)
	query := func(store *storage.Store, op string, n int64, args gameconfig.Row, abort bool) (any, error) {
		args["activityId"] = 820
		var out any
		_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.UnionAreaWarTreasure(rs[world], rs[acc], rs, op, nonce, n, args)
			if x == nil && abort {
				return errors.New("planned rollback")
			}
			return x
		})
		return out, er
	}
	wire := map[string]any{}
	for _, op := range []string{"treasureInfo", "optionalInfo"} {
		v, er := query(a, op, seq, gameconfig.Row{}, false)
		if er != nil {
			t.Fatal(er)
		}
		wire[op] = v
	}
	if _, err = query(a, "optional", seq, gameconfig.Row{"round": 1, "index": 1}, false); err != nil {
		t.Fatal(err)
	}
	seq++
	if _, err = query(a, "draw", seq, gameconfig.Row{"idx": 0, "level": 1}, true); err == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 101000)) != 10000 {
		t.Fatal("rollback leaked debit")
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := query(st, "draw", seq, gameconfig.Row{"idx": 0, "level": 1}, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = b.LoadOrCreate(acc, makers[acc])
	st, err := e.territoryTreasureState(r)
	if err != nil {
		t.Fatal(err)
	}
	if st.Draws != 1 {
		t.Fatalf("duplicate debit: %d", st.Draws)
	}
	expected := int64(10000 - 10)
	if st.Stage == 2 {
		expected += 5
	} else {
		expected++
	}
	seq++
	draws := int64(1)
	for st.Round == 1 {
		level := st.Stage
		idx := int64(0)
		for ; idx < 9; idx++ {
			used := false
			for _, slot := range st.Slots {
				if slot.Index == idx {
					used = true
				}
			}
			if !used {
				break
			}
		}
		out, er := query(a, "draw", seq, gameconfig.Row{"idx": idx, "level": level}, false)
		if er != nil {
			t.Fatal(er)
		}
		v := out.(map[string]any)
		expected -= 10
		expected += v["reward"].(*Award).Counts[0]
		draws++
		seq++
		wire["draw"] = v
		r, _ = b.LoadOrCreate(acc, makers[acc])
		st, er = e.territoryTreasureState(r)
		if er != nil {
			t.Fatal(er)
		}
	}
	if st.Completed != 1 || st.Stage != 1 || Get(r, Key(13005, 110066)) != 1 || Get(r, Key(13005, 101000)) != expected {
		t.Fatalf("conservation stage=%d rounds=%d money=%d want=%d", st.Stage, st.Completed, Get(r, Key(13005, 101000)), expected)
	}
	if _, err = query(a, "optional", seq, gameconfig.Row{"round": 1, "index": 0}, false); !IsRefusal(err) {
		t.Fatal("claimed choice changed")
	}
	// Reopen from the authoritative store and inspect conserved awards/progress.
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := e.territoryTreasureState(r)
	if err != nil || persisted.Draws != draws || Get(r, Key(13005, 110066)) != 1 {
		t.Fatal("reopen lost progress")
	}
	now = time.Unix(p+6*86400, 0)
	if _, err = query(a, "draw", seq, gameconfig.Row{"idx": 0, "level": 1}, false); !IsRefusal(err) {
		t.Fatal("settlement allowed draw")
	}
	now = time.Unix(p+7*86400+49*3600, 0)
	r, _ = a.LoadOrCreate(acc, makers[acc])
	persisted, err = e.territoryTreasureState(r)
	if err != nil || persisted.Draws != draws || persisted.WeeklyDraws != 0 || persisted.Round != 2 {
		t.Fatal("weekly reset corrupted permanent board")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		actor := makers[acc]()
		detail, er := e.UnionAreaWarDetail(actor)
		if er != nil {
			t.Fatal(er)
		}
		wire["detail"] = detail
		raw, _ := json.MarshalIndent(wire, "", "  ")
		if er = os.WriteFile(filepath.Join(d, "treasure-wire.json"), raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	t.Logf("dualStore=%v draws=%d money=%d flower=1 duplicate12 rollback reopen PASS", a != b, draws, expected)
}
