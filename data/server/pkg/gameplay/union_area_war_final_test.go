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

func TestTerritoryFinalTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	p, _, _ := e.activityPeriod()
	now = time.Unix(p+104*3600, 0)
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var er error
		if f := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); f != "" {
			st, er = storage.OpenConfig(f)
		} else {
			st, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return st
	}
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("territory-final-%d-world", stamp)
	accs := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("territory-final-%d-%d", stamp, i)
		accs = append(accs, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{"7001": fmt.Sprintf("Fixture%d", i)}}
			r.Set(5001, 1)
			r.Set(1061, 17)
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), 100)
			r.Set(Key(1022, 102001), 1)
			r.Set(Key(13005, 101000), 100)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, acc := range accs {
			r := rs[acc]
			uid := int64(1071 + i)
			u.Guilds[uid] = &UnionData{ID: uid, Leader: r.ID, Name: fmt.Sprintf("Guild%d", i), Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: acc}}}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, op string, seq int64, args gameconfig.Row, abort bool) (any, error) {
		args["activityId"] = 820
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			actor := rs[accs[1]]
			var x error
			if op == "guess" || op == "guess_reward" || op == "worship" {
				out, x = e.LimitedReceipt(actor, nonce, seq, op, args, func(clone *storage.Role) (any, error) { return e.UnionAreaWarFinal(rs[world], clone, rs, op, args) })
			} else if op == "baseInfo" {
				out, x = e.UnionAreaWarFoundation(rs[world], actor, rs, op, args)
			} else {
				out, x = e.UnionAreaWarFinal(rs[world], actor, rs, op, args)
			}
			if x == nil && abort {
				return errors.New("planned rollback")
			}
			return x
		})
		return out, er
	}
	if _, err = query(a, "guess", 1, gameconfig.Row{"unionIdArr": []int64{1071, 1071, 1072}}, false); !IsRefusal(err) {
		t.Fatal("duplicate choice accepted")
	}
	if _, err = query(a, "guess", 1, gameconfig.Row{"unionIdArr": []int64{1071, 1072, 1073}}, false); err != nil {
		t.Fatal(err)
	}
	wire := map[string]any{}
	wire["guess_info"], err = query(a, "guess_info", 2, gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	// Explicit isolated combat-ledger fixture; no production data is invented.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		return e.territoryRecordDamage(rs[world], &UnionAreaWarSceneState{Period: p, Round: 1, ServerID: 17, UnionID: 1071, Target: 1072}, rs[accs[0]].ID, 20, 0, 0, 1000)
	})
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(p+6*86400, 0)
	if _, err = query(a, "guess_reward", 3, gameconfig.Row{}, true); err == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(accs[1], makers[accs[1]])
	if Get(r, Key(13005, 101000)) != 100 {
		t.Fatal("rollback reward leaked")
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
			if _, er := query(st, "guess_reward", 3, gameconfig.Row{}, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = b.LoadOrCreate(accs[1], makers[accs[1]])
	if Get(r, Key(13005, 101000)) != 115 {
		t.Fatal("prediction duplicated")
	}
	for _, op := range []string{"guess_names", "baseInfo"} {
		wire[op], err = query(a, op, 4, gameconfig.Row{"param": 3}, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	wire["worship"], err = query(a, "worship", 4, gameconfig.Row{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = query(a, "worship", 5, gameconfig.Row{}, false); !IsRefusal(err) {
		t.Fatal("worship repeated")
	}
	if _, err = query(a, "guess", 5, gameconfig.Row{"unionIdArr": []int64{1071, 1072, 1073}}, false); !IsRefusal(err) {
		t.Fatal("settled prediction changed")
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(accs[1], makers[accs[1]])
	if err != nil || Get(r, Key(13005, 101000)) != 120 {
		t.Fatal("reopen award mismatch")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(wire, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "final-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("dualStore=%v guess=15 worship=5 concurrent12 rollback reopen PASS", a != b)
}
