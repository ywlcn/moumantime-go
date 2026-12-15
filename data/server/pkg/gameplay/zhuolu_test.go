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

func zhuoluFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role) {
	t.Helper()
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	r := &storage.Role{ID: 801, Account: "zhuolu-801", Attributes: map[string]any{}}
	r.Set(Key(2004, 6127), 1)
	r.Set(1061, 1)
	if er := e.Grant(r, NewAward(), 101000, 1000); er != nil {
		t.Fatal(er)
	}
	w := ZhuoluWorldInitial("zhuolu-world")
	if _, er := e.Zhuolu(w, r, "getUserData", nil); er != nil {
		t.Fatal(er)
	}
	return e, w, r
}
func TestZhuoluInventoryRecoveryPersistsAnchor(t *testing.T) {
	e, _, r := zhuoluFixture(t)
	if err := Spend(r, 167002, 2); err != nil {
		t.Fatal(err)
	}
	now := e.Now().Add(20 * time.Minute)
	e.Now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if err := e.ZhuoluRecoverItem(r); err != nil {
			t.Fatal(err)
		}
		if n := Get(r, Key(13005, 167002)); n != 29 {
			t.Fatalf("duplicate or missing recovery: %d", n)
		}
	}
	s, err := e.zhuoluState(r)
	if err != nil || s.EnergyAnchor != now.Unix() || Get(r, Key(4005, 167002)) != now.Unix() {
		t.Fatalf("anchor not persisted: %+v %v", s, err)
	}
	r.Set(Key(2004, 6127), 0)
	if err := e.ZhuoluRecoverItem(r); !IsRefusal(err) {
		t.Fatalf("locked recovery accepted: %v", err)
	}
}

func TestZhuoluProducerFormationFightRecoveryAndNativeFixture(t *testing.T) {
	e, w, r := zhuoluFixture(t)
	call := func(op string, a gameconfig.Row) any {
		t.Helper()
		out, er := e.Zhuolu(w, r, op, a)
		if er != nil {
			t.Fatalf("%s: %v", op, er)
		}
		return out
	}
	initial := call("getUserData", nil)
	recruit := call("recruit", nil)
	if Get(r, Key(13005, 167002)) != 28 || Get(r, Key(13005, 167003)) != 10 {
		t.Fatal("real recruit assets")
	}
	s, _ := e.zhuoluState(r)
	first := s.Serial
	call("wearEquip", gameconfig.Row{"uniqueId": first, "index": int64(12)})
	if Get(r, 12305) != 155 {
		t.Fatal("native center hero power", Get(r, 12305))
	}
	fight := call("crusade", nil)
	if Get(r, 11305) != 1 {
		t.Fatal("real first kill")
	}
	money := Get(r, Key(13005, 167003))
	call("crusade", nil)
	if Get(r, Key(13005, 167003)) != money {
		t.Fatal("repeat boss awarded")
	}
	if _, er := e.GenericActivityCommand(r, 856, "buyMall", map[string]any{"mallId": int64(2), "count": int64(50)}); er != nil {
		t.Fatal(er)
	}
	call("useItem", gameconfig.Row{"itemId": int64(167001), "count": int64(50)})
	for i := 0; i < 60; i++ {
		call("recruit", nil)
	}
	call("openPos", gameconfig.Row{"index": int64(11)})
	for i := 0; i < 9; i++ {
		call("upgradeEquip", gameconfig.Row{"uniqueId": first})
	}
	fight = call("crusade", nil)
	if Get(r, 11305) < 3 {
		t.Fatal("upgraded fight gate")
	}
	call("lockEquip", gameconfig.Row{"uniqueId": int64(2), "lock": true})
	if _, er := e.Zhuolu(w, r, "recycleEquip", gameconfig.Row{"uniqueId": []any{int64(2)}}); !IsRefusal(er) {
		t.Fatal("locked recycle accepted")
	}
	call("lockEquip", gameconfig.Row{"uniqueId": int64(2), "lock": false})
	call("recycleEquip", gameconfig.Row{"uniqueId": []any{int64(2)}})
	var elixir int64
	for id := int64(167004); id <= 167008; id++ {
		if Get(r, Key(13005, id)) >= 2 {
			elixir = id + 5
			break
		}
	}
	if elixir == 0 {
		t.Fatal("13 real materials fail pigeonhole")
	}
	call("makeBuffItem", gameconfig.Row{"itemId": elixir})
	call("useItem", gameconfig.Row{"itemId": elixir, "count": int64(1)})
	if Get(r, Key(9305, elixir)) != 3 {
		t.Fatal("buff not persisted")
	}
	if _, er := e.GenericActivityCommand(r, 856, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)}); er != nil {
		t.Fatal(er)
	}
	before := Get(r, Key(13005, 167002))
	call("useItem", gameconfig.Row{"itemId": int64(167001), "count": int64(2)})
	if Get(r, Key(13005, 167002)) != before+4 {
		t.Fatal("ticket conversion")
	}
	now := e.Now().Add(40 * time.Minute)
	e.Now = func() time.Time { return now }
	call("getUserData", nil)
	if Get(r, Key(13005, 167002)) != before+6 {
		t.Fatal("energy recovery")
	}
	call("resetPos", nil)
	s, _ = e.zhuoluState(r)
	if zhuoluOpenCount(s) != 1 || s.Pos[12] != 0 {
		t.Fatal("reset formation")
	}
	if path := os.Getenv("ZHUOLU_NATIVE_FIXTURE"); path != "" {
		detail, er := e.GenericActivityDetail(r, 856)
		if er != nil {
			t.Fatal(er)
		}
		raw, _ := json.Marshal(map[string]any{"initial": initial, "detail": detail, "recruit": recruit, "fight": fight, "final": call("getUserData", nil)})
		if er = os.WriteFile(path, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
func TestZhuoluRareEquipmentRulesAndWeekBoundary(t *testing.T) {
	e, w, r := zhuoluFixture(t)
	s, _ := e.zhuoluState(r)
	s.Level = 5
	s.Top = 5
	s.Pos[11] = 0
	s.Pos[13] = 0
	s.Equips[1] = &zhuoluEquip{ID: 1, Item: 167100, Level: 5, Base: 5, Param: []gameconfig.Row{}}
	s.Equips[2] = &zhuoluEquip{ID: 2, Item: 167130, Level: 3, Base: 3, Param: []gameconfig.Row{}}
	s.Equips[3] = &zhuoluEquip{ID: 3, Item: 167138, Level: 5, Base: 5, Param: []gameconfig.Row{{"type": int64(1), "value": int64(0)}}}
	s.Serial = 3
	s.Pos[12] = 1
	s.Pos[11] = 2
	s.Pos[13] = 3
	if er := writePrivate(r, "zhuolu:v1", s); er != nil {
		t.Fatal(er)
	}
	for _, p := range [][2]int64{{167130, 15}, {167014, 30}} {
		if er := e.Grant(r, NewAward(), p[0], p[1]); er != nil {
			t.Fatal(er)
		}
	}
	// Explicit rare-state fixture tests matching native math; does not claim a
	// forced rare drop from the randomized real recruitment producer.
	for i := 0; i < 5; i++ {
		if _, er := e.Zhuolu(w, r, "upgradeEquip", gameconfig.Row{"uniqueId": int64(2)}); er != nil {
			t.Fatal(er)
		}
	}
	if Get(r, Key(13005, 167130)) != 0 {
		t.Fatal("beast physical consumption")
	}
	for i := 0; i < 12; i++ {
		if _, er := e.Zhuolu(w, r, "equipClear", gameconfig.Row{"uniqueId": int64(3)}); er != nil {
			t.Fatal(er)
		}
	}
	if Get(r, Key(13005, 167014)) != 10 {
		t.Fatal("god physical consumption")
	}
	if _, er := e.Zhuolu(w, r, "equipClear", gameconfig.Row{"uniqueId": int64(3)}); !IsRefusal(er) {
		t.Fatal("god cap")
	}
	s, _ = e.zhuoluState(r)
	if len(s.Equips[3].Param) != 2 {
		t.Fatal("native god param count")
	}
	if zhuoluPower(s) != 664 {
		t.Fatal("native beast/god math", zhuoluPower(s))
	}
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	if _, er := e.Zhuolu(w, r, "recruit", nil); !IsRefusal(er) {
		t.Fatal("settlement mutation")
	}
	if _, er := e.Zhuolu(w, r, "getUserData", nil); er != nil {
		t.Fatal(er)
	}
	now = now.Add(24 * time.Hour)
	if _, er := e.Zhuolu(w, r, "getUserData", nil); er != nil {
		t.Fatal(er)
	}
	s, _ = e.zhuoluState(r)
	if len(s.Equips) != 0 || s.Level != 1 {
		t.Fatal("weekly state reset")
	}
}
func TestZhuoluConcurrentPartialEnergyRollbackReopen(t *testing.T) {
	e, w, r := zhuoluFixture(t)
	suffix := fmt.Sprint(time.Now().UnixNano())
	r.Account += suffix
	w.Account += suffix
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
	makers := map[string]func() *storage.Role{r.Account: func() *storage.Role { return r }, w.Account: func() *storage.Role { return w }}
	nonce := fmt.Sprintf("%016x", e.Sec()) + "1234567890abcdef1234567890abcdef"
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := one
			if i%2 == 1 {
				st = two
			}
			_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
				_, er := e.LimitedReceipt(rs[r.Account], nonce, 1, "battleOfZhuolu.recruit", gameconfig.Row{}, func(c *storage.Role) (any, error) { return e.Zhuolu(rs[w.Account], c, "recruit", nil) })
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
	saved, _ := two.LoadOrCreate(r.Account, makers[r.Account])
	s, _ := e.zhuoluState(saved)
	if len(s.Equips) != 1 || Get(saved, Key(13005, 167002)) != 28 || Get(saved, Key(13005, 167003)) != 10 {
		t.Fatal("repeated partial-energy charge")
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.LimitedReceipt(rs[r.Account], nonce, 1, "battleOfZhuolu.recruit", gameconfig.Row{"bad": int64(1)}, func(c *storage.Role) (any, error) { return e.Zhuolu(rs[w.Account], c, "recruit", nil) })
		return er
	})
	if !IsRefusal(er) {
		t.Fatal("fingerprint replay accepted")
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, er := e.Zhuolu(rs[w.Account], rs[r.Account], "recruit", nil); er != nil {
			return er
		}
		return errors.New("injected asset rollback")
	})
	if er == nil {
		t.Fatal("rollback accepted")
	}
	if cfg != "" {
		third, er := storage.OpenConfig(cfg)
		if er != nil {
			t.Fatal(er)
		}
		defer third.Close()
		saved, er = third.LoadOrCreate(r.Account, makers[r.Account])
		if er != nil {
			t.Fatal(er)
		}
	} else {
		saved, _ = two.LoadOrCreate(r.Account, makers[r.Account])
	}
	s, _ = e.zhuoluState(saved)
	if len(s.Equips) != 1 || Get(saved, Key(13005, 167002)) != 28 {
		t.Fatal("rollback/reopen loss")
	}
	_, er = one.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, c := range []struct {
			op string
			a  gameconfig.Row
		}{{"wearEquip", gameconfig.Row{"uniqueId": int64(1), "index": int64(12)}}, {"crusade", nil}, {"recruit", nil}} {
			if _, er := e.Zhuolu(rs[w.Account], rs[r.Account], c.op, c.a); er != nil {
				return er
			}
		}
		return nil
	})
	if er != nil {
		t.Fatal(er)
	}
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
				arg := gameconfig.Row{"uniqueId": int64(1)}
				_, er := e.LimitedReceipt(rs[r.Account], nonce, 2, "battleOfZhuolu.upgradeEquip", arg, func(c *storage.Role) (any, error) { return e.Zhuolu(rs[w.Account], c, "upgradeEquip", arg) })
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
	saved, _ = two.LoadOrCreate(r.Account, makers[r.Account])
	s, _ = e.zhuoluState(saved)
	if s.Equips[1].Level != 2 || Get(saved, Key(13005, 167003)) != 10 {
		t.Fatal("partial coin upgrade duplicated")
	}
}
