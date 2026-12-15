package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestWonderlandBatchTransactions(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(p+2*86400, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, er = storage.OpenConfig(cfg)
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
	world := fmt.Sprintf("wonder-batch-%d-world", stamp)
	acc := fmt.Sprintf("wonder-batch-%d-role", stamp)
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, acc: func() *storage.Role {
		r := teamPveTestRole(t, e, stamp/1000, acc)
		r.Set(Key(2004, 6160), 1)
		r.Set(Key(2004, 116), 1)
		r.Set(5015, 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 170120), 10)
		r.Set(Key(13005, 101000), 1000)
		return r
	}}
	positions := []WonderlandPosition{{25, 14}, {24, 14}, {25, 13}, {26, 14}, {24, 13}, {26, 13}, {25, 12}, {24, 12}, {26, 12}}
	_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r, w := rs[acc], rs[world]
		if _, er := e.WonderlandFoundation(w, r, "enterActivity", 819); er != nil {
			return er
		}
		if _, er := e.WonderlandMove(w, r, 819, 1, WonderlandPosition{25, 15}); er != nil {
			return er
		}
		if _, _, _, er := e.WonderlandBatch(w, r, 819, positions); !IsRefusal(er) {
			return errors.New("unpaid helper accepted")
		}
		r.Set(Key(13005, 101000), 99)
		if _, er := e.GenericActivityCommand(r, 819, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); !IsRefusal(er) {
			return errors.New("underfunded purchase accepted")
		}
		r.Set(Key(13005, 101000), 1000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("%016x%032x", e.Sec(), stamp)
	query := func(st *storage.Store, seq int64, buy, abort bool) (any, error) {
		var out any
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.LimitedReceipt(rs[acc], nonce, seq, "wonder-batch", buy, func(r *storage.Role) (any, error) {
				if buy {
					return e.GenericActivityCommand(r, 819, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)})
				}
				v, _, _, er := e.WonderlandBatch(rs[world], r, 819, positions)
				return v, er
			})
			if er == nil && abort {
				return errors.New("planned rollback")
			}
			return er
		})
		return out, er
	}
	if _, err = query(a, 1, true, true); err == nil {
		t.Fatal("missing fund rollback")
	}
	r, _ := b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 101000)) != 1000 || Get(r, Key(13005, 170120)) != 10 {
		t.Fatal("fund rollback leaked")
	}
	parallel := func(seq int64, buy bool) {
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := a
				if i%2 == 1 {
					st = b
				}
				if _, er := query(st, seq, buy, false); er != nil {
					t.Error(er)
				}
			}(i)
		}
		wg.Wait()
	}
	parallel(1, true)
	r, _ = b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 101000)) != 900 || Get(r, Key(13005, 170120)) != 15 {
		t.Fatal("fund duplicate debit/award")
	}
	if _, err = query(a, 2, false, true); err == nil {
		t.Fatal("missing batch rollback")
	}
	r, _ = b.LoadOrCreate(acc, makers[acc])
	if Get(r, Key(13005, 101000)) != 900 || Get(r, Key(13005, 170120)) != 15 {
		t.Fatal("batch rollback leaked")
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		bad := append([]WonderlandPosition{}, positions...)
		bad[8] = bad[0]
		if _, _, _, er := e.WonderlandBatch(rs[world], rs[acc], 819, bad); !IsRefusal(er) {
			return errors.New("duplicate tile accepted")
		}
		bad = append([]WonderlandPosition{}, positions...)
		bad[8].X = 250
		if _, _, _, er := e.WonderlandBatch(rs[world], rs[acc], 819, bad); !IsRefusal(er) {
			return errors.New("remote tile accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	parallel(2, false)
	out, err := query(a, 2, false, false)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var response struct {
		ExploreResult []any `json:"exploreResult"`
	}
	json.Unmarshal(raw, &response)
	n := int64(len(response.ExploreResult))
	if n < 1 || n > 9 {
		t.Fatal("invalid batch result")
	}
	if _, err = query(a, 3, false, false); !IsRefusal(err) {
		t.Fatal("already discovered batch accepted")
	}
	c := open()
	defer c.Close()
	r, err = c.LoadOrCreate(acc, makers[acc])
	if err != nil || Get(r, Key(13005, 170120)) != 15-n {
		t.Fatal("reopen energy not conserved")
	}
	u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
	if u.Explored < n {
		t.Fatal("actual discovery count missing")
	}
	summary, _ := readPrivate[*WonderlandAutoSummary](r, "wonderland:auto-summary:v1")
	if summary == nil || int64(len(summary.Rows)) != n {
		t.Fatal("summary not actual")
	}
	detail, err := e.WonderlandDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	if d := os.Getenv("FAST_B_WIRE_DIR"); d != "" {
		raw, _ = json.MarshalIndent(map[string]any{"batch": out, "detail": detail, "positions": positions}, "", "  ")
		if err = os.WriteFile(filepath.Join(d, "batch-wire.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		before := Get(r, Key(13005, 101000))
		if _, er := e.GenericActivityCommand(r, 819, "getFundsAward", map[string]any{}); er != nil {
			return er
		}
		if Get(r, Key(13005, 101000)) != before+6 {
			return errors.New("real fund milestone reward mismatch")
		}
		if _, er := e.GenericActivityCommand(r, 819, "getFundsAward", map[string]any{}); !IsRefusal(er) {
			return errors.New("duplicate fund claim accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("dualStore=%v fund100 copper/5energy actual batch%d energy; concurrent12 fund+batch/rollback/reopen/real milestone PASS", a != b, n)
}

func TestWonderlandBatchEnergyBoundary(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	w := &storage.Role{Account: "batch-boundary-world", Attributes: map[string]any{}}
	r := teamPveTestRole(t, e, 99201, "batch-boundary")
	r.Set(Key(2004, 6160), 1)
	r.Set(Key(2004, 116), 1)
	r.Set(5015, 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(13005, 101000), 1000)
	if _, err := e.WonderlandFoundation(w, r, "enterActivity", 819); err != nil {
		t.Fatal(err)
	}
	if _, err := e.WonderlandMove(w, r, 819, 1, WonderlandPosition{25, 15}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GenericActivityCommand(r, 819, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if err := e.WonderlandRecoverItem(r); err != nil {
		t.Fatal(err)
	}
	r.Set(Key(13005, 170120), 0)
	positions := []WonderlandPosition{{25, 14}, {24, 14}, {25, 13}, {26, 14}, {24, 13}, {26, 13}, {25, 12}, {24, 12}, {26, 12}}
	if _, _, _, err := e.WonderlandBatch(w, r, 819, positions); !IsRefusal(err) {
		t.Fatal("zero energy accepted")
	}
	r.Set(Key(13005, 170120), 1)
	out, _, _, err := e.WonderlandBatch(w, r, 819, positions)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["exploreResult"].([]any)) != 1 || Get(r, Key(13005, 170120)) != 0 {
		t.Fatal("partial batch overspent")
	}
	now += 7 * 86400
	if !IsRefusal(e.WonderlandHelperAllowed(r)) {
		t.Fatal("previous period fund carried over")
	}
}
