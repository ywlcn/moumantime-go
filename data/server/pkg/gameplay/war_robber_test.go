package gameplay

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWarRobberActualBattleReceiptAndRollback(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC).Unix()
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
	prefix := fmt.Sprintf("war-robber-%d", time.Now().UnixNano())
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
			u.Guilds[1].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
			r.Set(1052, 1)
			r.Set(3061, now-8*86400)
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(90041, 1), 100000000)
			r.Set(Key(13005, 110346), 10)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", now, 1)
	seq := int64(1)
	fight := gameconfig.Row{"pathList": []any{int64(2001)}, "soldierType": int64(1), "targetRobber": int64(1), "posTid": int64(24), "count": int64(100000000)}
	call := func(st *storage.Store, op string, args gameconfig.Row) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.LimitedReceipt(rs[actor], nonce, seq, "war."+op, args, func(clone *storage.Role) (any, error) { return e.WarRobber(rs[world], clone, op, args) })
			return x
		})
		return out, er
	}
	if _, err = call(a, "sweepRobber", gameconfig.Row{"robberTid": 1, "cityTid": 2001, "count": 1}); err == nil {
		t.Fatal("unearned sweep")
	}
	if _, err = call(a, "fightRobber", fight); err != nil {
		t.Fatal(err)
	}
	if _, err = call(b, "fightRobber", fight); err != nil {
		t.Fatal(err)
	}
	r, _ := a.LoadOrCreate(actor, makers[actor])
	if Get(r, 54041) != 1 {
		t.Fatal("duplicate fight charged")
	}
	st, _ := readPrivate[warRobberState](r, "war:robber:v1")
	end := st.Armies[1].End
	now = end - 1
	seq++
	v, err := call(a, "settleRobber", gameconfig.Row{})
	if err != nil || len(v.([]WarRobberResult)) != 0 {
		t.Fatalf("early settle %v %v", v, err)
	}
	now = end
	seq++
	v, err = call(a, "settleRobber", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	reports := v.([]WarRobberResult)
	if len(reports) != 1 || !reports[0].Win {
		t.Fatalf("actual fixture power failed %v", reports)
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	first := Get(r, Key(13005, 110365))
	if first != 1000000 || Get(r, 57041) != 1 {
		t.Fatalf("reward %d", first)
	}
	seq++
	v, err = call(a, "settleRobber", gameconfig.Row{})
	if err != nil || len(v.([]WarRobberResult)) != 0 {
		t.Fatal("report redelivered")
	}
	seq++
	sweep := gameconfig.Row{"robberTid": int64(1), "cityTid": int64(2001), "count": int64(2)}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := call(st, "sweepRobber", sweep); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = a.LoadOrCreate(actor, makers[actor])
	if Get(r, Key(13005, 110365)) != 3000000 || Get(r, Key(13005, 110346)) != 9 || Get(r, 54041) != 3 {
		t.Fatalf("award/debit duplicate %+v", r.Attributes)
	}
	seq++
	before, _ := json.Marshal(r)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[actor], nonce, seq, "war.sweepRobber", sweep, func(c *storage.Role) (any, error) { return e.WarRobber(rs[world], c, "sweepRobber", sweep) })
		if er != nil {
			return er
		}
		return fmt.Errorf("injected commit failure")
	})
	if err == nil {
		t.Fatal("failure missing")
	}
	r, _ = b.LoadOrCreate(actor, makers[actor])
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("rollback leaked")
	}
	now += 86400
	seq++
	if _, err = call(a, "sweepRobber", gameconfig.Row{"robberTid": 1, "cityTid": 2001, "count": 2}); err != nil {
		t.Fatal(err)
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	if Get(r, 54041) != 2 || Get(r, 55041) != 0 || Get(r, Key(13005, 110346)) != 9 {
		t.Fatal("daily reset")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		r.Set(Key(90041, 1), 1)
		r.Set(Key(89041, 1), 0)
		return writePrivate(r, "war:robber:v1", warRobberState{})
	})
	if err != nil {
		t.Fatal(err)
	}
	seq++
	fight["count"] = int64(1)
	if _, err = call(a, "fightRobber", fight); err != nil {
		t.Fatal(err)
	}
	now += 60
	seq++
	v, err = call(a, "settleRobber", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.([]WarRobberResult)) != 1 || v.([]WarRobberResult)[0].Win {
		t.Fatalf("weak fixture must lose %v", v)
	}
	seq++
	if _, err = call(a, "sweepRobber", sweep); err == nil {
		t.Fatal("loss unlocked sweep")
	}
	r, _ = a.LoadOrCreate(actor, makers[actor])
	history, er := readPrivate[[]WarPersonalRecord](r, "war:records")
	if er != nil || len(history) != 2 || !history[0].Win || history[1].Win || history[1].Robber == nil || history[1].Attack != nil {
		t.Fatalf("native battle history %#v %v", history, er)
	}
	// Replay the old-save shape: returned real battle, missing personal history.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		st, er := readPrivate[warRobberState](r, "war:robber:v1")
		if er != nil {
			return er
		}
		st.Armies[1].RecordSaved = false
		if er = writePrivate(r, "war:robber:v1", st); er != nil {
			return er
		}
		return writePrivate(r, "war:records", history[:1])
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeRole, _ := a.LoadOrCreate(actor, makers[actor])
	assets, _ := json.Marshal(beforeRole.Attributes)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i%2 == 1 {
				store = b
			}
			_, er := store.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.WarRobberSync(rs[actor]) })
			if er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	saved, er := c.LoadOrCreate(actor, makers[actor])
	if er != nil {
		t.Fatal(er)
	}
	afterAssets, _ := json.Marshal(saved.Attributes)
	if string(assets) != string(afterAssets) {
		t.Fatal("migration changed assets")
	}
	history, er = readPrivate[[]WarPersonalRecord](saved, "war:records")
	if er != nil || len(history) != 2 {
		t.Fatalf("migration duplicate %d %v", len(history), er)
	}
	shared, _ := c.LoadOrCreate(world, makers[world])
	out, er := e.WarRecords(shared, saved)
	if er != nil {
		t.Fatal(er)
	}
	raw, er := msgpack.Marshal(out)
	if er != nil {
		t.Fatal(er)
	}
	if file := os.Getenv("WAR_ROBBER_RECORD_WIRE"); file != "" {
		if er = os.WriteFile(file, []byte(base64.StdEncoding.EncodeToString(raw)), 0600); er != nil {
			t.Fatal(er)
		}
	}
	var legacy WarPersonalRecord
	if er = json.Unmarshal([]byte(`{"tid":101,"cityAtk":{"tid":2001,"score":1,"fightInfo":{"otherRid":0,"otherTeam":{"tid":102}}}}`), &legacy); er != nil {
		t.Fatal(er)
	}
	if legacy.Attack == nil || legacy.Attack.Tid != 2001 || legacy.Robber != nil {
		t.Fatal("legacy city report lost")
	}
}
