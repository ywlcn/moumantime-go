package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

var seaTestNonce = fmt.Sprintf("%016x0123456789abcdef0123456789abcdef", time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC).Unix())

func seaTreasureFixture(t *testing.T) (*Engine, *storage.Role) {
	t.Helper()
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }}
	r := &storage.Role{ID: 1, Account: "sea-fixture", Attributes: map[string]any{}}
	r.Set(Key(2004, 8028), 1)
	r.Set(5001, 99)
	r.Set(1061, 1)
	if err = e.Grant(r, NewAward(), 105001, 1000); err != nil {
		t.Fatal(err)
	}
	return e, r
}
func seaTreasureChoose(t *testing.T, e *Engine, r *storage.Role) {
	t.Helper()
	if _, err := e.SeaTreasure(r, 832, "selectBigReward", seaTestNonce, 1, []SeaTreasureSelect{{1, 0, 0}, {1, 1, 1}}); err != nil {
		t.Fatal(err)
	}
}
func seaBytes(r *storage.Role) string { b, _ := json.Marshal(r); return string(b) }
func TestSeaTreasureEconomyReplayAndLoop(t *testing.T) {
	e, r := seaTreasureFixture(t)
	seaTreasureChoose(t, e, r)
	st, _ := e.seaTreasureState(r)
	st.Draws = 5
	_ = writePrivate(r, seaTreasureKey, st)
	for seq := int64(2); seq <= 9; seq++ {
		before := songAutoClone(r)
		old, _ := e.seaTreasureState(r)
		out, err := e.SeaTreasure(r, 832, "oneKeyExplore", seaTestNonce, seq, nil)
		if err != nil {
			t.Fatal(err)
		}
		rs := out.(map[string]any)["results"].([]any)
		delta := map[int64]int64{Key(13005, 105001): -int64(len(rs))}
		for _, v := range rs {
			land := v.(map[string]any)["landStep"].(map[string]any)
			awards := []*Award{land["cellReward"].(*Award), land["passStartReward"].(*Award)}
			if hit := land["bigRewardHit"]; hit != nil {
				awards = append(awards, hit.(map[string]any)["reward"].(*Award))
			}
			for _, a := range awards {
				for i, id := range a.IDs {
					delta[id] += a.Counts[i]
				}
			}
		}
		for id, n := range delta {
			if Get(r, id)-Get(before, id) != n {
				t.Fatalf("award mismatch %d", id)
			}
		}
		next, _ := e.seaTreasureState(r)
		if next.Round != old.Round+1 || next.Draws != old.Draws+int64(len(rs)) || len(rs) > 24 {
			t.Fatal("round/count", next)
		}
		snap := seaBytes(r)
		replay, err := e.SeaTreasure(r, 832, "oneKeyExplore", seaTestNonce, seq, nil)
		if err != nil || seaBytes(r) != snap {
			t.Fatal("replay changed", err)
		}
		a, _ := json.Marshal(out)
		b, _ := json.Marshal(replay)
		var av, bv any
		_ = json.Unmarshal(a, &av)
		_ = json.Unmarshal(b, &bv)
		if !reflect.DeepEqual(av, bv) {
			t.Fatal("different replay")
		}
	}
	st, _ = e.seaTreasureState(r)
	if st.Loops != 2 || st.Remaining != [4]int64{1, 1, 1, 1} {
		t.Fatal("pool did not loop", st)
	}
}
func TestSeaTreasureRefusalAtomicityAndSettings(t *testing.T) {
	e, r := seaTreasureFixture(t)
	before := seaBytes(r)
	if _, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 1, nil); !IsRefusal(err) || seaBytes(r) != before {
		t.Fatal("unchosen mutation", err)
	}
	if _, err := e.SeaTreasure(r, 832, "selectBigReward", seaTestNonce, 1, []SeaTreasureSelect{{1, 0, 0}, {1, 1, 0}}); !IsRefusal(err) || seaBytes(r) != before {
		t.Fatal("duplicate selection", err)
	}
	seaTreasureChoose(t, e, r)
	if err := e.SeaTreasureSetting(r, Key(3328, 832), 1); !IsRefusal(err) {
		t.Fatal("early setting")
	}
	st, _ := e.seaTreasureState(r)
	st.Draws = 5
	st.Pos = 0
	_ = writePrivate(r, seaTreasureKey, st)
	r.Set(Key(13005, 105001), 1)
	before = seaBytes(r)
	if _, err := e.SeaTreasure(r, 832, "oneKeyExplore", seaTestNonce, 2, nil); !IsRefusal(err) || seaBytes(r) != before {
		t.Fatal("partial one-key charge", err)
	}
	if err := e.SeaTreasureSetting(r, Key(3328, 832), 1); err != nil {
		t.Fatal(err)
	}
	if err := e.SeaTreasureSetting(r, Key(1328, 832), 99); !IsRefusal(err) {
		t.Fatal("forged count")
	}
	st.Remaining[0] = 0
	_ = writePrivate(r, seaTreasureKey, st)
	if _, err := e.SeaTreasure(r, 832, "selectBigReward", seaTestNonce, 2, []SeaTreasureSelect{{1, 1, 0}}); !IsRefusal(err) {
		t.Fatal("claimed group change")
	}
	if _, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 1, nil); !IsRefusal(err) {
		t.Fatal("reused sequence")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC) }
	if _, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil); !IsRefusal(err) {
		t.Fatal("closed activity")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	st, _ = e.seaTreasureState(r)
	if st.Draws != 5 || st.Round != 1 || st.Remaining[0] != 0 {
		t.Fatal("week lost progress")
	}
}
func TestSeaTreasureCatalogAndWire(t *testing.T) {
	e, r := seaTreasureFixture(t)
	detail, err := e.GenericActivityDetail(r, 832)
	if err != nil {
		t.Fatal(err)
	}
	seaTreasureChoose(t, e, r)
	enter, err := e.SeaTreasure(r, 832, "enter", seaTestNonce, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SEA_TREASURE_WIRE"); p != "" {
		b, _ := json.MarshalIndent(map[string]any{"detail": detail, "enter": enter, "explore": out}, "", "  ")
		if err = os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := Get(r, Key(13005, 105001))
	_, err = e.GenericActivityCommand(r, 832, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 105001))-before != 3 {
		t.Fatal("daily gift")
	}
	if _, err = e.GenericActivityCommand(r, 832, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)}); !IsRefusal(err) {
		t.Fatal("duplicate gift", err)
	}
}
func TestSeaTreasureRealDBTransactions(t *testing.T) {
	run := os.Getenv("SEA_TREASURE_DB_RUN")
	if run == "" {
		t.Skip("explicit isolated database run only")
	}
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Fatal("configuration required")
	}
	e, r := seaTreasureFixture(t)
	r.ID = time.Now().UnixMilli()
	r.Account = "sea-treasure-" + run
	seaTreasureChoose(t, e, r)
	st, _ := e.seaTreasureState(r)
	st.Pos = 7
	_ = writePrivate(r, seaTreasureKey, st)
	r.Set(Key(13005, 105001), 1)
	open := func() *storage.Store {
		s, err := storage.OpenConfig(file)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	txn := func(s *storage.Store, seq int64, abort bool) (*storage.Role, error) {
		return s.Transaction(r.Account, func() *storage.Role { return songAutoClone(r) }, func(p *storage.Role) error {
			_, err := e.SeaTreasure(p, 832, "explore", seaTestNonce, seq, nil)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("injected abort")
			}
			return nil
		})
	}
	if _, err := txn(a, 2, true); err == nil || IsRefusal(err) {
		t.Fatal("abort missing", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := txn(s, 2, false)
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	c := open()
	defer c.Close()
	saved, err := txn(c, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := e.seaTreasureState(saved)
	if got.Draws != 1 || Get(saved, Key(13005, 105001)) != 0 || Get(saved, Key(13005, 105005)) != 1 {
		t.Fatal("duplicate debit/reward", got)
	}
	snap := seaBytes(saved)
	if _, err = txn(c, 3, false); !IsRefusal(err) {
		t.Fatal("overspend", err)
	}
	last, err := txn(b, 2, false)
	if err != nil || !reflect.DeepEqual(snap, seaBytes(last)) {
		t.Fatal("reopen/rollback changed", err)
	}
	t.Log(fmt.Sprintf("isolated nonce %s: 16 dual-Store retries, single debit+score, rollback, reopen passed", run))
}

func TestSeaTreasureWeekAndReceiptExpiry(t *testing.T) {
	e, r := seaTreasureFixture(t)
	seaTreasureChoose(t, e, r)
	out, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := e.seaTreasureState(r)
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	newer, _ := e.seaTreasureState(r)
	if newer.Pos != old.Pos || newer.Round != old.Round || newer.Selected != old.Selected || newer.Remaining != old.Remaining || newer.Draws != old.Draws || newer.WeeklyDraws != 0 {
		t.Fatal("week reset permanent progress")
	}
	before := seaBytes(r)
	reply, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil)
	if err != nil || seaBytes(r) != before {
		t.Fatal("week replay charged", err)
	}
	a, _ := json.Marshal(out)
	var av any
	_ = json.Unmarshal(a, &av)
	if !reflect.DeepEqual(av, reply) {
		t.Fatal("week replay changed")
	}
	e.Now = func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) }
	newer, _ = e.seaTreasureState(r)
	if len(newer.Receipts) != 0 {
		t.Fatal("expired receipts not cleared")
	}
	if _, err = e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil); !IsRefusal(err) {
		t.Fatal("expired identity charged")
	}
	nonce := fmt.Sprintf("%016x0123456789abcdef0123456789abcdef", e.Sec())
	if _, err = e.SeaTreasure(r, 832, "explore", nonce, 3, nil); err != nil {
		t.Fatal("new session permanently blocked", err)
	}
}

func TestSeaTreasureReceiptCapacityAndExactExpiry(t *testing.T) {
	e, r := seaTreasureFixture(t)
	seaTreasureChoose(t, e, r)
	st, _ := e.seaTreasureState(r)
	st.Receipts = map[string]seaTreasureReceipt{}
	for i := 0; i < 511; i++ {
		st.Receipts[fmt.Sprintf("%016x%032x", e.Sec(), i)] = seaTreasureReceipt{Sequence: 1, Operation: "explore", Fingerprint: "null", Reply: json.RawMessage(`{}`)}
	}
	if err := writePrivate(r, seaTreasureKey, st); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil); err != nil {
		t.Fatal("511 capacity", err)
	}
	other := fmt.Sprintf("%016x%032x", e.Sec(), 9999)
	if _, err := e.SeaTreasure(r, 832, "explore", other, 3, nil); !IsRefusal(err) {
		t.Fatal("512 capacity not guarded")
	}
	old := e.Sec()
	if !SeaTreasureNonceLive(seaTestNonce, old+8*86400-1) || SeaTreasureNonceLive(seaTestNonce, old+8*86400) {
		t.Fatal("expiry boundary")
	}
	e.Now = func() time.Time { return time.Unix(old+8*86400, 0) }
	if _, err := e.SeaTreasure(r, 832, "explore", seaTestNonce, 2, nil); !IsRefusal(err) {
		t.Fatal("expired pruned identity accepted")
	}
	other = fmt.Sprintf("%016x%032x", e.Sec(), 9999)
	if _, err := e.SeaTreasure(r, 832, "explore", other, 3, nil); err != nil {
		t.Fatal("capacity did not release", err)
	}
	st, _ = e.seaTreasureState(r)
	st.WeeklyDraws = 100000
	st.Draws = 100005
	_ = writePrivate(r, seaTreasureKey, st)
	if _, err := e.SeaTreasure(r, 832, "explore", other, 4, nil); !IsRefusal(err) {
		t.Fatal("weekly quota")
	}
	e.Now = func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) }
	if _, err := e.SeaTreasure(r, 832, "explore", other, 4, nil); err != nil {
		t.Fatal("quota permanent lock", err)
	}
	st, _ = e.seaTreasureState(r)
	if st.Draws != 100006 || st.WeeklyDraws != 1 {
		t.Fatal("quota reset lost cumulative count")
	}
}
