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

func TestLionTreasureAtomicSharedAwards(t *testing.T) {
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
	prefix := fmt.Sprintf("lion-fast-%d", time.Now().UnixNano())
	actor, world := prefix+"a", prefix+"w"
	inits := map[string]func() *storage.Role{}
	for i, acc := range []string{actor, world} {
		inits[acc] = func() *storage.Role {
			r := &storage.Role{ID: 918440 + int64(i), Account: acc, Attributes: map[string]any{}}
			if acc == actor {
				r.Set(Key(2004, 3005), true)
				r.Set(Key(13005, 101000), 100)
			}
			return r
		}
	}
	tx := func(st *storage.Store, fn func(map[string]*storage.Role) error) error {
		_, er := st.TransactionMany(inits, fn)
		return er
	}
	nonce := fmt.Sprintf("%016x%032x", now.Unix(), 844)
	seq := int64(1)
	op := "firstEnter"
	n := int64(0)
	run := func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[actor], nonce, seq, "lionTreasure."+op, []any{n}, func(c *storage.Role) (any, error) { return e.LionTreasure(rs[world], c, op, n, false) })
		return er
	}
	race := func() {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := a
				if i%2 == 1 {
					st = b
				}
				if er := tx(st, run); er != nil {
					t.Error(er)
				}
			}(i)
		}
		wg.Wait()
	}
	abort := errors.New("abort")
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := run(rs); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	race()
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if Get(rs[actor], Key(13005, 101000)) != 103 {
			return errors.New("gift duplicated")
		}
		_, er := e.LionTreasure(rs[world], rs[actor], "setBatchDraw", 0, true)
		if !IsRefusal(er) {
			return errors.New("early batch")
		}
		_, er = e.LionTreasure(rs[world], rs[actor], "selectRareAward", 0, false)
		return er
	}); er != nil {
		t.Fatal(er)
	}
	seq++
	op = "draw"
	n = 1
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if er := run(rs); er != nil {
			return er
		}
		return abort
	}); !errors.Is(er, abort) {
		t.Fatal(er)
	}
	race()
	if er := tx(a, func(rs map[string]*storage.Role) error {
		s, er := e.lionState(rs[actor])
		if er != nil {
			return er
		}
		if s.Count != 1 || s.Luck != 1 {
			return errors.New("draw duplicated")
		}
		receipts, er := readPrivate[map[string]limitedReceipt](rs[actor], "limited-receipts:v1")
		if er != nil {
			return er
		}
		var reply struct {
			Award Award `json:"award"`
		}
		if er = json.Unmarshal(receipts[nonce].Reply, &reply); er != nil {
			return er
		}
		expected := map[int64]int64{101000: 102}
		for i, key := range reply.Award.IDs {
			expected[key/100000] += reply.Award.Counts[i]
		}
		for item, n := range expected {
			if Get(rs[actor], Key(13005, item)) != n {
				return fmt.Errorf("concurrent award/debit mismatch for %d", item)
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	for i := 0; i < 9; i++ {
		seq++
		if er := tx(a, run); er != nil {
			t.Fatal(er)
		}
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		s, er := e.lionState(rs[actor])
		if er != nil {
			return er
		}
		if s.Count != 10 || s.Luck != 0 || s.Rare[0] != 1 || s.Choice != -1 {
			return errors.New("pity/selection mismatch")
		}
		pub, er := readPrivate[lionTreasurePublic](rs[world], "lion-treasure:public:v1")
		if er != nil {
			return er
		}
		if len(pub.Notices) != 1 || pub.Notices[0].RoleID != rs[actor].ID || pub.Notices[0].Award != "112001=5" {
			return errors.New("false/missing broadcast")
		}
		if _, er = e.LionTreasure(rs[world], rs[actor], "setBatchDraw", 0, true); er != nil {
			return er
		}
		_, er = e.LionTreasure(rs[world], rs[actor], "selectRareAward", 1, false)
		return er
	}); er != nil {
		t.Fatal(er)
	}
	seq++
	n = 10
	race()
	c := open()
	defer c.Close()
	if er := tx(c, func(rs map[string]*storage.Role) error {
		s, er := e.lionState(rs[actor])
		if er != nil {
			return er
		}
		if s.Count != 20 || s.Rare[1] != 1 || s.Choice != -1 || !s.Batch {
			return errors.New("batch/reopen mismatch")
		}
		pub, er := readPrivate[lionTreasurePublic](rs[world], "lion-treasure:public:v1")
		if er != nil {
			return er
		}
		if len(pub.Notices) != 2 {
			return errors.New("notice replay duplicated")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		if _, er := e.LionTreasure(rs[world], rs[actor], "selectRareAward", 0, false); er != nil {
			return er
		}
		rs[actor].Set(Key(13005, 101000), 0)
		_, er := e.LionTreasure(rs[world], rs[actor], "draw", 10, false)
		return er
	}); !IsRefusal(er) {
		t.Fatal("insufficient balance accepted", er)
	}
	now = now.Add(6 * 24 * time.Hour)
	seq++
	if er := tx(a, run); !IsRefusal(er) {
		t.Fatal("closed draw", er)
	}
	now = now.Add(24 * time.Hour)
	if er := tx(a, func(rs map[string]*storage.Role) error {
		before := Get(rs[actor], Key(13005, 101000))
		if _, er := e.LionTreasure(rs[world], rs[actor], "firstEnter", 0, false); er != nil {
			return er
		}
		if Get(rs[actor], Key(13005, 101000)) != before+3 {
			return errors.New("new period gift")
		}
		s, er := e.lionState(rs[actor])
		if er != nil {
			return er
		}
		if s.Count != 0 || s.Choice != -1 || s.Batch {
			return errors.New("period reset")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
