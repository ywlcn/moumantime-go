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

func TestTerritoryDragonTransactions(t *testing.T) {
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
	world := fmt.Sprintf("territory-dragon-%d-world", stamp)
	accs := []string{}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i := 0; i < 3; i++ {
		acc := fmt.Sprintf("territory-dragon-%d-%d", stamp, i)
		accs = append(accs, acc)
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{"7001": fmt.Sprintf("DragonFixture%d", i)}}
			r.Set(5001, 1)
			r.Set(1061, 17)
			r.Set(Key(2004, 1022), 1)
			r.Set(Key(55099, 1), 100)
			r.Set(61099, 400)
			r.Set(Key(1022, 102001), 1)
			r.Set(Key(1022, 102002), 1)
			r.Set(Key(13005, 101000), 100)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
		for i, acc := range accs {
			r := rs[acc]
			uid := int64(1071 + i)
			u.Guilds[uid] = &UnionData{ID: uid, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: acc}}}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, seq, target int64, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			args := gameconfig.Row{"activityId": 820, "targetUnionId": target}
			var x error
			out, x = e.LimitedReceipt(rs[accs[0]], nonce, seq, "summon_dragon", args, func(actor *storage.Role) (any, error) { return e.UnionAreaWarDragon(rs[world], actor, rs, args) })
			if x == nil && abort {
				return errors.New("planned rollback")
			}
			return x
		})
		return out, er
	}
	if _, err = query(a, 1, 1072, true); err == nil {
		t.Fatal("rollback missing")
	}
	r, _ := b.LoadOrCreate(accs[0], makers[accs[0]])
	if Get(r, Key(13005, 101000)) != 100 {
		t.Fatal("rollback coin leaked")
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
			if _, er := query(st, 1, 1072, false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	shared, _ := b.LoadOrCreate(world, makers[world])
	city, err := readPrivate[*UnionAreaWarCity](shared, "union-area-war:city:17:1072")
	if err != nil || city.CurHP != 600 {
		t.Fatalf("same seq damage duplicated: %+v %v", city, err)
	}
	first, err := query(a, 1, 1072, false)
	if err != nil {
		t.Fatal(err)
	}
	out, err := query(a, 2, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	v := out.(map[string]any)
	if v["totalDamage"].(int64) != 400 || len(v["killResultList"].([]any)) != 2 {
		t.Fatal("horizontal budget or roster wrong")
	}
	award := v["showReward"].(*Award)
	reward := int64(0)
	for _, n := range award.Counts {
		reward += n
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(accs[0], makers[accs[0]])
	if err != nil || Get(r, Key(13005, 101000)) != 80+reward {
		t.Fatal("dragon did not charge exactly 10 each")
	}
	energy, err := e.territoryEnergyState(r, 1071)
	if err != nil || energy.Energy != 0 || energy.Paid != 0 || energy.Total != 3 {
		t.Fatalf("normal energy modified %+v", energy)
	}
	shared, err = c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	pairs, err := readPrivate[*TerritoryPairLedger](shared, "union-area-war:pairs-v1:17:1")
	if err != nil || pairs.Damage[1071][1072] != 600 || pairs.Damage[1071][1073] != 200 {
		t.Fatal("pair accounting mismatch")
	}
	if _, err = query(a, 3, 1071, false); !IsRefusal(err) {
		t.Fatal("self target allowed")
	}
	now = time.Unix(p+6*86400, 0)
	if _, err = query(a, 3, 1072, false); !IsRefusal(err) {
		t.Fatal("settlement tactic allowed")
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ := json.MarshalIndent(map[string]any{"vertical": first, "horizontal": v}, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "dragon-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("dualStore=%v debit20 reward%d damage800 duplicate12 rollback reopen normalEnergyUntouched PASS", a != b, reward)
}
