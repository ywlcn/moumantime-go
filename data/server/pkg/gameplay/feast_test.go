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

func feastFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role, *storage.Role) {
	t.Helper()
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC) }
	w := FeastWorldInitial("feast-world")
	makeRole := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Account: fmt.Sprint("feast-", id), Attributes: map[string]any{}}
		r.Set(Key(2004, 8013), 1)
		r.Set(1061, 1)
		if er := e.Grant(r, NewAward(), 101000, 1000); er != nil {
			t.Fatal(er)
		}
		if _, er := e.Feast(w, r, nil, "enter", nil); er != nil {
			t.Fatal(er)
		}
		return r
	}
	return e, w, makeRole(701), makeRole(702)
}
func TestFeastRealFarmCookingOrdersBanquetAndAuto(t *testing.T) {
	e, w, a, b := feastFixture(t)
	for _, id := range []int64{6301, 6302, 6310} {
		if err := e.Guide(a, id); err != nil {
			t.Fatal("native initial guide", id, err)
		}
	}
	peers := map[string]*storage.Role{a.Account: a, b.Account: b}
	call := func(r *storage.Role, op string, args gameconfig.Row) any {
		t.Helper()
		v, er := e.Feast(w, r, peers, op, args)
		if er != nil {
			t.Fatalf("%s: %v", op, er)
		}
		return v
	}
	sl := func(ids ...int64) []any {
		o := []any{}
		for _, id := range ids {
			o = append(o, id)
		}
		return o
	}
	call(a, "plant", gameconfig.Row{"slotIdList": sl(101, 102), "cropIdList": sl(172101, 172101)})
	if _, er := e.Feast(w, a, peers, "harvest", gameconfig.Row{"slotIdList": sl(101)}); !IsRefusal(er) {
		t.Fatal("early harvest", er)
	}
	call(b, "assist", gameconfig.Row{"targetPlayerId": a.ID, "slotIdList": sl(101)})
	if Get(b, Key(13005, 172101)) != 1 {
		t.Fatal("assistant crop reward")
	}
	call(a, "speedUp", gameconfig.Row{"slotIdList": sl(101), "countList": sl(1)})
	call(a, "harvest", gameconfig.Row{"slotIdList": sl(101)})
	now := e.Now().Add(20 * time.Minute)
	e.Now = func() time.Time { return now }
	call(a, "harvest", gameconfig.Row{"slotIdList": sl(102)})
	if Get(a, 5316) != 2 {
		t.Fatal("real XP level")
	}
	if err := e.FeastUISetting(a, Key(23316, 2), 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Guide(a, 6303); err != nil {
		t.Fatal("native level2 guide", err)
	}
	call(a, "unlockAreaSlot", gameconfig.Row{"slotId": int64(103)})
	if _, er := e.Feast(w, a, peers, "unlockAreaSlot", gameconfig.Row{"slotId": int64(301)}); !IsRefusal(er) {
		t.Fatal("future plot accepted")
	}
	// Produce all ingredients through configured plots and elapsed time.
	for round := 0; round < 6; round++ {
		call(a, "plant", gameconfig.Row{"slotIdList": sl(101, 102, 103), "cropIdList": sl(172101, 172106, 172103)})
		now = now.Add(20 * time.Minute)
		call(a, "harvest", gameconfig.Row{"slotIdList": sl(101, 102, 103)})
	}
	call(a, "cook", gameconfig.Row{"dishId": int64(172321), "count": int64(1)})
	if err := e.Guide(a, 6304); err != nil {
		t.Fatal("native harvested guide", err)
	}
	s, _ := e.feastWorld(w)
	order := s.Members[a.ID].Orders[0]
	row := e.Config.Get("FeastDish", order.Item)
	for i, v := range row.A("need_items") {
		id := gameconfig.Number(v)
		need := gameconfig.Number(row.A("need_items_counts")[i])
		if Get(a, Key(13005, id)) < need {
			t.Fatalf("order cannot be produced at level2: %d", id)
		}
	}
	call(a, "cook", gameconfig.Row{"dishId": order.Item, "count": int64(1)})
	call(a, "submitOrder", gameconfig.Row{"slotId": order.Slot, "needItem": order.Item})
	if err := e.Guide(a, 6305); err != nil {
		t.Fatal("native order guide", err)
	}
	if Get(a, 5316) != 3 {
		t.Fatal("order XP level3")
	}
	if err := e.FeastUISetting(a, Key(23316, 3), 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Guide(a, 6306); err != nil {
		t.Fatal("native level3 guide", err)
	}
	if _, er := e.GenericActivityCommand(a, 854, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); er != nil {
		t.Fatal(er)
	}
	call(a, "saveSettings", gameconfig.Row{"slotIdList": sl(101), "cropIdList": sl(172101)})
	call(a, "startAuto", nil)
	now = now.Add(40 * time.Minute)
	before := Get(a, Key(13005, 172101))
	call(a, "enter", nil)
	if Get(a, Key(13005, 172101)) != before+2 {
		t.Fatal("auto elapsed harvest")
	}
	call(a, "enter", nil)
	if Get(a, Key(13005, 172101)) != before+2 {
		t.Fatal("auto replay")
	}
	auto := call(a, "endAuto", nil).(map[string]any)
	if auto["duration"] != int64(2400000) {
		t.Fatal(auto)
	}
	// Produce the newly unlocked ingredients before hosting a real banquet.
	call(a, "clear", gameconfig.Row{"slotIdList": sl(101)})
	for round := 0; round < 2; round++ {
		call(a, "plant", gameconfig.Row{"slotIdList": sl(101, 102), "cropIdList": sl(172102, 172104)})
		now = now.Add(20 * time.Minute)
		call(a, "harvest", gameconfig.Row{"slotIdList": sl(101, 102)})
	}
	call(a, "cook", gameconfig.Row{"dishId": int64(172321), "count": int64(1)})
	call(a, "cook", gameconfig.Row{"dishId": int64(172322), "count": int64(1)})
	if err := e.Guide(a, 6308); err != nil {
		t.Fatal("native banquet ingredients guide", err)
	}
	call(a, "hostBanquet", gameconfig.Row{"openTid": int64(11), "count": int64(1)})
	if err := e.Guide(a, 6309); err != nil {
		t.Fatal("native banquet guide", err)
	}
	s, _ = e.feastWorld(w)
	id := s.Serial
	hostBefore := Get(a, 10316)
	join := call(b, "joinBanquet", gameconfig.Row{"targetPlayerId": a.ID, "banquetIndex": id})
	if Get(b, 10316) != 50 || Get(a, 10316) != hostBefore+10 {
		t.Fatal("real attendee score")
	}
	if _, er := e.Feast(w, b, peers, "joinBanquet", gameconfig.Row{"targetPlayerId": a.ID, "banquetIndex": id}); !IsRefusal(er) {
		t.Fatal("duplicate attendee")
	}
	now = now.Add(20 * time.Minute)
	ended := call(a, "enter", nil).(map[string]any)["banquetInfoList"]
	call(a, "reportBanquet", gameconfig.Row{"banquetIndexList": sl(id)})
	beforeScore := Get(a, 10316)
	call(a, "reportBanquet", gameconfig.Row{"banquetIndexList": sl(id)})
	if Get(a, 10316) != beforeScore {
		t.Fatal("report regranted")
	}
	call(a, "quickBanquet", gameconfig.Row{"openTid": int64(11), "count": int64(1)})
	if path := os.Getenv("FEAST_NATIVE_FIXTURE"); path != "" {
		detail, er := e.GenericActivityDetail(a, 854)
		if er != nil {
			t.Fatal(er)
		}
		out := map[string]any{"detail": detail, "enter": call(a, "enter", nil), "visit": call(b, "visitArea", gameconfig.Row{"targetPlayerId": a.ID}), "dinner": call(a, "visitBanquet", gameconfig.Row{"targetPlayerId": a.ID}), "join": join, "ended": ended, "auto": auto}
		raw, _ := json.Marshal(out)
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
func TestFeastConcurrentPartialInventoryRollbackReopen(t *testing.T) {
	e, w, a, b := feastFixture(t)
	suffix := fmt.Sprint(time.Now().UnixNano())
	w.Account += suffix
	a.Account += suffix
	b.Account += suffix
	w = FeastWorldInitial(w.Account)
	for _, r := range []*storage.Role{a, b} {
		if _, er := e.Feast(w, r, nil, "enter", nil); er != nil {
			t.Fatal(er)
		}
	}
	one, er := storage.New(t.TempDir())
	if er != nil {
		t.Fatal(er)
	}
	two := one
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if cfg != "" {
		one, er = storage.OpenConfig(cfg)
		if er != nil {
			t.Fatal(er)
		}
		two, er = storage.OpenConfig(cfg)
		if er != nil {
			t.Fatal(er)
		}
	}
	defer one.Close()
	if two != one {
		defer two.Close()
	}
	makers := map[string]func() *storage.Role{a.Account: func() *storage.Role { return a }, b.Account: func() *storage.Role { return b }, w.Account: func() *storage.Role { return w }}
	// Real physical ingredients: one planted plot, real speed-item purchase,
	// then repeat plant/speed/harvest. No direct test inventory for recipes.
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[a.Account]
		if _, er := e.GenericActivityCommand(r, 854, "buyMall", map[string]any{"mallId": int64(4), "count": int64(10)}); er != nil {
			return er
		}
		for round := 0; round < 2; round++ {
			for _, cmd := range []struct {
				op  string
				arg gameconfig.Row
			}{{"plant", gameconfig.Row{"slotIdList": []any{int64(102)}, "cropIdList": []any{int64(172101)}}}, {"speedUp", gameconfig.Row{"slotIdList": []any{int64(102)}, "countList": []any{int64(1)}}}, {"harvest", gameconfig.Row{"slotIdList": []any{int64(102)}}}} {
				if _, er := e.Feast(rs[w.Account], r, rs, cmd.op, cmd.arg); er != nil {
					return er
				}
			}
		}
		if _, er := e.GenericActivityCommand(r, 854, "buyMall", map[string]any{"mallId": int64(4), "count": int64(12)}); er != nil {
			return er
		}
		for i := 0; i < 10; i++ {
			for _, cmd := range []struct {
				op  string
				arg gameconfig.Row
			}{{"plant", gameconfig.Row{"slotIdList": []any{int64(101), int64(102)}, "cropIdList": []any{int64(172101), int64(172103)}}}, {"speedUp", gameconfig.Row{"slotIdList": []any{int64(101), int64(102)}, "countList": []any{int64(1), int64(1)}}}, {"harvest", gameconfig.Row{"slotIdList": []any{int64(101), int64(102)}}}} {
				if _, er := e.Feast(rs[w.Account], r, rs, cmd.op, cmd.arg); er != nil {
					return er
				}
			}
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	if er != nil {
		t.Fatal(er)
	}
	arg := gameconfig.Row{"dishId": int64(172321), "count": int64(1)}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := one
			if i%2 != 0 {
				st = two
			}
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.LimitedReceipt(rs[a.Account], nonce, 1, "feast.cook", arg, func(c *storage.Role) (any, error) { return e.Feast(rs[w.Account], c, rs, "cook", arg) })
				return er
			})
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
	saved, er := two.LoadOrCreate(a.Account, makers[a.Account])
	if er != nil {
		t.Fatal(er)
	}
	if Get(saved, Key(13005, 172321)) != 1 || Get(saved, Key(13005, 172101)) != 11 {
		t.Fatalf("partial inventory replay: dish=%d crop=%d", Get(saved, Key(13005, 172321)), Get(saved, Key(13005, 172101)))
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[a.Account], nonce, 1, "feast.cook", gameconfig.Row{"dishId": int64(172321), "count": int64(2)}, func(c *storage.Role) (any, error) { return e.Feast(rs[w.Account], c, rs, "cook", arg) })
		return er
	})
	if !IsRefusal(er) {
		t.Fatal("fingerprint accepted", er)
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.Feast(rs[w.Account], rs[a.Account], rs, "cook", arg); er != nil {
			return er
		}
		return errors.New("injected persistence rollback")
	})
	if er == nil {
		t.Fatal("rollback accepted")
	}
	again, _ := one.LoadOrCreate(a.Account, makers[a.Account])
	if Get(again, Key(13005, 172321)) != 1 {
		t.Fatal("rollback leaked")
	}
	if cfg != "" {
		third, er := storage.OpenConfig(cfg)
		if er != nil {
			t.Fatal(er)
		}
		defer third.Close()
		again, er = third.LoadOrCreate(a.Account, makers[a.Account])
		if er != nil || Get(again, Key(13005, 172321)) != 1 {
			t.Fatal("reopen lost", er)
		}
	}
	// A second real production chain unlocks two banquets. Concurrent retry
	// must credit both the guest and host once while leaving another seat.
	var banquet int64
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[a.Account]
		call := func(op string, x gameconfig.Row) error { _, err := e.Feast(rs[w.Account], r, rs, op, x); return err }
		// The remaining level2 ingredient unlocks every possible blue order.
		if er := call("plant", gameconfig.Row{"slotIdList": []any{int64(101)}, "cropIdList": []any{int64(172106)}}); er != nil {
			return er
		}
		now := e.Now().Add(20 * time.Minute)
		e.Now = func() time.Time { return now }
		if er := call("harvest", gameconfig.Row{"slotIdList": []any{int64(101)}}); er != nil {
			return er
		}
		state, er := e.feastWorld(rs[w.Account])
		if er != nil {
			return er
		}
		order := state.Members[a.ID].Orders[0]
		if er := call("cook", gameconfig.Row{"dishId": order.Item, "count": int64(1)}); er != nil {
			return er
		}
		if er := call("submitOrder", gameconfig.Row{"slotId": order.Slot, "needItem": order.Item}); er != nil {
			return er
		}
		for i := 0; i < 2; i++ {
			if er := call("plant", gameconfig.Row{"slotIdList": []any{int64(101), int64(102)}, "cropIdList": []any{int64(172102), int64(172104)}}); er != nil {
				return er
			}
			now = now.Add(20 * time.Minute)
			if er := call("harvest", gameconfig.Row{"slotIdList": []any{int64(101), int64(102)}}); er != nil {
				return er
			}
		}
		if er := call("hostBanquet", gameconfig.Row{"openTid": int64(11), "count": int64(2)}); er != nil {
			return er
		}
		state, er = e.feastWorld(rs[w.Account])
		banquet = state.Serial
		return er
	})
	if er != nil {
		t.Fatal("real banquet setup", er)
	}
	hostBefore, _ := one.LoadOrCreate(a.Account, makers[a.Account])
	hostScore := Get(hostBefore, 10316)
	nonce = fmt.Sprintf("%016x", e.Sec()) + "abcdef1234567890abcdef1234567890"
	joinArgs := gameconfig.Row{"targetPlayerId": a.ID, "banquetIndex": banquet}
	errs = make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := one
			if i%2 == 1 {
				st = two
			}
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.LimitedReceipt(rs[b.Account], nonce, 2, "feast.joinBanquet", joinArgs, func(c *storage.Role) (any, error) { return e.Feast(rs[w.Account], c, rs, "joinBanquet", joinArgs) })
				return er
			})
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
	guest, _ := two.LoadOrCreate(b.Account, makers[b.Account])
	host, _ := two.LoadOrCreate(a.Account, makers[a.Account])
	if Get(guest, 10316) != 50 || Get(guest, 2316) != 1 || Get(host, 10316) != hostScore+10 {
		t.Fatal("concurrent guest/host duplicated")
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.Feast(rs[w.Account], rs[b.Account], rs, "joinBanquet", gameconfig.Row{"targetPlayerId": a.ID, "banquetIndex": banquet - 1})
		if er != nil {
			return er
		}
		return errors.New("injected cross-player rollback")
	})
	if er == nil {
		t.Fatal("guest rollback accepted")
	}
	host, _ = two.LoadOrCreate(a.Account, makers[a.Account])
	guest, _ = two.LoadOrCreate(b.Account, makers[b.Account])
	if Get(host, 10316) != hostScore+10 || Get(guest, 10316) != 50 {
		t.Fatal("cross-player rollback leaked")
	}
}
