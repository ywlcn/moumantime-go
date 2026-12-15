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

func TestWarBoxesRealProducerAtomicConcurrent(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC).Unix())
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(clock.Load(), 0) }}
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
	prefix := fmt.Sprintf("mass-real-%d", time.Now().UnixNano())
	world, p1, p2 := prefix+"-world", prefix+"-1", prefix+"-2"
	accounts := []string{world, p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"}
	base := time.Now().UnixNano()%1000000000000 + 1000000
	makers := map[string]func() *storage.Role{}
	for i, acc := range accounts {
		makers[acc] = func() *storage.Role {
			return &storage.Role{Account: acc, ID: base + int64(i), Attributes: map[string]any{}}
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Level: 5, Leader: rs[p1].ID, Members: map[int64]UnionMember{}}}}
		for _, acc := range []string{p1, p2, prefix + "-3", prefix + "-4", prefix + "-5"} {
			r := rs[acc]
			u.Guilds[1].Members[r.ID] = UnionMember{ID: r.ID, Account: acc}
			r.Set(3061, e.Sec()-8*86400)
			r.Set(Key(2004, 5006), true)
			r.Set(Key(2004, 2013), true)
			r.Set(Key(2004, 5077), true)
			r.Set(Key(2021, 1), 101)
			r.Set(Key(13005, 101040), 40)
			if er := e.WarFoundationSync(r); er != nil {
				return er
			}
			if Get(r, 76041) != 0 {
				return errors.New("free reserve injected")
			}
		}
		return writePrivate(rs[world], "unions", u)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Native MMass.isMassUnlock adds 2013; ordinary war entry only needs 5006.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[p1]
		r.Set(Key(2004, 2013), false)
		if _, er := e.WarMassCommand(rs[world], r, rs, "enter", nil); er != nil {
			return er
		}
		if _, er := e.WarMassCommand(rs[world], r, rs, "ping", nil); er != nil {
			return er
		}
		if _, er := e.WarMassCommand(rs[world], r, rs, "getMassInfoList", nil); !IsRefusal(er) {
			return errors.New("locked mass readable")
		}
		r.Set(Key(2004, 2013), true)
		return nil
	})
	if err != nil {
		t.Fatal("war-only entry boundary", err)
	}
	clock.Add(3600)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, acc := range []string{p1, p2} {
			if er := e.WarSummon(rs[acc], []any{map[string]any{"soldierType": int64(1), "count": int64(1000)}}); er != nil {
				return er
			}
			if Get(rs[acc], 76041) != 9000 {
				return errors.New("natural reserve debit wrong")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, who, op string, args gameconfig.Row) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.WarMassCommand(rs[world], rs[who], rs, op, args)
			return er
		})
		return out, er
	}
	list, err := call(a, p1, "getEventList", nil)
	if err != nil {
		t.Fatal(err)
	}
	rooms := list.(map[string]any)["massInfoList"].([]any)
	if len(rooms) != 1 {
		t.Fatal("discovery", list)
	}
	room := rooms[0].(map[string]any)
	id, city := room["massId"].(int64), room["eventCityTid"].(int64)
	begin := gameconfig.Row{"massId": id, "soldier": int64(1), "count": int64(1000), "timeIdx": int64(0), "pathList": []any{city}}
	if _, err = call(a, p2, "begin", begin); !IsRefusal(err) {
		t.Fatal("nonleader begin", err)
	}
	var started atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, er := call(s, p1, "begin", begin)
			if er == nil {
				started.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if started.Load() != 1 {
		t.Fatal("begin count", started.Load())
	}
	join := gameconfig.Row{"massId": id, "soldier": int64(1), "count": int64(1000), "pathList": []any{city}}
	if _, err = call(b, p2, "join", join); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, p2, "join", join); !IsRefusal(err) {
		t.Fatal("duplicate join", err)
	}
	clock.Add(301)
	abort := errors.New("abort after actual battle awards and gift journal")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.WarMassCommand(rs[world], rs[p1], rs, "getMassInfoList", nil); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal("settlement abort", err)
	}
	before, err := b.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	v, err := readWarMass(before)
	if err != nil || v.Rooms[id].Finished {
		t.Fatal("aborted settlement leaked", err)
	}
	ledger, err := readUnionShareLedger(before)
	if err != nil || len(ledger.Entries) != 0 {
		t.Fatal("aborted gift leaked", err)
	}
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			if _, er := call(s, p1, "getMassInfoList", nil); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	v, err = readWarMass(saved)
	if err != nil {
		t.Fatal(err)
	}
	done := v.Rooms[id]
	if !done.Finished || !done.Win || done.GiftID == 0 {
		t.Fatal("computed battle missing", done)
	}
	ledger, err = readUnionShareLedger(saved)
	if err != nil || len(ledger.Entries) != 1 {
		t.Fatal("gift duplicate or absent", err)
	}
	honor, err := e.honorLedger(saved)
	if err != nil || honor.Guilds[1] == nil || honor.Guilds[1].Honor != 10*cfg.Get("GrabMassEvent", done.EventTid).N("lv") || len(honor.Events) != 1 {
		t.Fatal("mass honor replay duplicated", err)
	}
	for _, acc := range []string{p1, p2} {
		r, er := c.LoadOrCreate(acc, makers[acc])
		if er != nil {
			t.Fatal(er)
		}
		if Get(r, Key(90041, 1)) != 990 || Get(r, Key(89041, 1)) != 0 {
			t.Fatal("actual troop loss or busy flag", acc)
		}
		if acc == p1 && Get(r, Key(13005, 110299)) != 1 {
			t.Fatal("mass leader gift token")
		}
	}

	nonce := fmt.Sprintf("%016x", e.Sec()) + "00000000000000000000000000000000"
	invoke := func(st *storage.Store, acc, op string, args gameconfig.Row, seq int64) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.WarBoxes(rs[world], rs[acc], op, args, nonce, seq)
			return er
		})
		return out, er
	}
	// Abort after debit/allocation: both are restored by the enclosing transaction.
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.WarBoxes(rs[world], rs[p1], "useBox", gameconfig.Row{"tid": int64(1)}, nonce, 1)
		if er != nil {
			return er
		}
		return errors.New("rollback")
	})
	if err == nil {
		t.Fatal("rollback expected")
	}
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := invoke(st, p1, "useBox", gameconfig.Row{"tid": int64(1)}, 1); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	leader, err := c.LoadOrCreate(p1, makers[p1])
	if err != nil || Get(leader, Key(13005, 110299)) != 0 {
		t.Fatal("gift debit", err)
	}
	pending, err := invoke(c, p2, "getBoxList", nil, 0)
	if err != nil || len(pending.([]any)) != 1 {
		t.Fatal("missing allocation", err)
	}
	claim := gameconfig.Row{"tidList": []any{int64(110312)}, "countList": []any{int64(1)}}
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			if _, er := invoke(st, p2, "getBox", claim, 2); er != nil {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	receiver, err := c.LoadOrCreate(p2, makers[p2])
	if err != nil || Get(receiver, Key(13005, 110312)) != 1 {
		t.Fatal("duplicate reward", err)
	}
	if _, err = invoke(c, p2, "getBox", claim, 3); !IsRefusal(err) {
		t.Fatal("unearned second claim", err)
	}
	if _, err = invoke(c, p1, "useBox", gameconfig.Row{"tid": int64(1)}, 2); !IsRefusal(err) {
		t.Fatal("invented second gift", err)
	}
	result, err := invoke(c, p2, "getBox", claim, 2)
	if err != nil {
		t.Fatal("committed replay after reopen", err)
	}
	records, err := invoke(c, p1, "boxRecord", nil, 0)
	if err != nil || len(records.([]any)) != 1 {
		t.Fatal("record", err)
	}
	if dest := os.Getenv("FAST_A_BOX_FIXTURE"); dest != "" {
		blob, _ := json.Marshal(map[string]any{"pending": pending, "award": result, "records": records})
		if err = os.WriteFile(dest, blob, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
