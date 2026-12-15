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

func TestWarAutoFinishActualProducerAndConcurrentAwards(t *testing.T) {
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
	prefix := fmt.Sprintf("war-auto-%d", time.Now().UnixNano())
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

	nonce := fmt.Sprintf("%016x%032x", now, 3)
	seq := int64(1)
	call := func(st *storage.Store, fail bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, x = e.LimitedReceipt(rs[actor], nonce, seq, "warGrab.autoFinish", gameconfig.Row{}, func(c *storage.Role) (any, error) { return e.WarAutoFinish(rs[world], c) })
			if x != nil {
				return x
			}
			if fail {
				return fmt.Errorf("injected helper commit failure")
			}
			return nil
		})
		return out, er
	}
	if _, err = call(a, false); err == nil {
		t.Fatal("disabled/unowned assistant accepted")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[actor]
		r.Set(Key(2004, 2013), true)
		r.Set(Key(90041, 1), Get(r, Key(37041, 1)))
		if er := e.StartAssistantTrial(r); er != nil {
			return er
		}
		if er := e.SaveAssistantSwitches(r, []AssistantSwitch{{ID: 19, Open: true}}); er != nil {
			return er
		}
		if er := e.Grant(r, NewAward(), 110171, 7); er != nil {
			return er
		}
		return e.WarPersonalSync(r, true)
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := a.LoadOrCreate(actor, makers[actor])
	pre, _ := json.Marshal(before)
	if _, err = call(a, true); err == nil {
		t.Fatal("missing rollback")
	}
	r, _ := b.LoadOrCreate(actor, makers[actor])
	post, _ := json.Marshal(r)
	if string(pre) != string(post) {
		t.Fatal("helper rollback leaked potion/award/event")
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
			v, er := call(st, false)
			if er != nil {
				t.Error(er)
				return
			}
			raw, _ := json.Marshal(v)
			var result WarAutoFinishResult
			if er = json.Unmarshal(raw, &result); er != nil || result.EventCount != 5 || result.CostItemCount != 7 || result.ItemLack {
				t.Errorf("result %s %v", raw, er)
			}
		}(i)
	}
	wg.Wait()
	r, _ = a.LoadOrCreate(actor, makers[actor])
	slots, _ := WarPersonalSlots(r)
	audit, _ := readPrivate[[]WarAutoEvent](r, "war:auto-events:v1")
	if len(slots) != 0 || len(audit) != 5 || Get(r, Key(13005, 110171)) != 5 || Get(r, Key(13005, 101040)) != 1 {
		t.Fatal("repeated awards/debit or missing actual events", len(slots), len(audit), Get(r, Key(13005, 101040)))
	}
	fights := 0
	for _, v := range audit {
		if v.Type == 202 {
			fights++
			if v.Win != (v.OwnPower >= v.EnemyPower) || v.Loss <= 0 {
				t.Fatal("unearned battle win")
			}
		}
	}
	if fights != 2 {
		t.Fatal("actual battle producer missing")
	}
	seq++
	if _, err = call(a, false); err == nil {
		t.Fatal("new sequence bypassed daily assistant")
	}
	now += 86400
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := Spend(rs[actor], 110171, Get(rs[actor], Key(13005, 110171))); er != nil {
			return er
		}
		return e.WarPersonalSync(rs[actor], true)
	})
	if err != nil {
		t.Fatal(err)
	}
	seq++
	v, err := call(a, false)
	if err != nil {
		t.Fatal(err)
	}
	res := v.(*WarAutoFinishResult)
	if !res.ItemLack || res.CostItemCount != 0 || res.EventCount != 3 {
		t.Fatalf("partial affordable result %+v", res)
	}
	r, _ = b.LoadOrCreate(actor, makers[actor])
	slots, _ = WarPersonalSlots(r)
	if len(slots) != 2 {
		t.Fatal("unaffordable battles disappeared")
	}
}
