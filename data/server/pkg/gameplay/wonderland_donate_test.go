package gameplay

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWonderlandDonateDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	now := p + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	prefix := fmt.Sprintf("wonder-donate-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b", prefix + "-solo"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, account := range accounts {
		makers[account] = func() *storage.Role {
			r := teamPveTestRole(t, e, int64(36001+i), account)
			r.Set(Key(2004, 6160), 1)
			r.Set(1061, 1)
			r.Set(Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 170123), 6)
			r.Set(Key(13005, 101000), 0)
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, err := s.TransactionMany(makers, f)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		u := &UnionRegistry{Guilds: map[int64]*UnionData{778: {ID: 778, Leader: 36001, Members: map[int64]UnionMember{}}}}
		for _, account := range accounts[:2] {
			r := rs[account]
			u.Guilds[778].Members[r.ID] = UnionMember{ID: r.ID, Account: account, Job: 1}
		}
		if err := writePrivate(rs[world], "unions", u); err != nil {
			return err
		}
		for _, account := range accounts {
			if _, err := e.WonderlandFoundation(rs[world], rs[account], "enterActivity", 819); err != nil {
				return err
			}
		}
		return nil
	}))
	donate := func(rs map[string]*storage.Role, i int, n int64) error {
		_, _, err := e.WonderlandDonate(rs[world], rs[accounts[i]], rs, n)
		return err
	}
	abort := errors.New("forced donate rollback")
	if err := tx(a, func(rs map[string]*storage.Role) error {
		if er := donate(rs, 0, 4); er != nil {
			return er
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	must(tx(a, func(rs map[string]*storage.Role) error {
		x, _ := readPrivate[*wonderDonateReceipt](rs[accounts[0]], wonderDonateKey)
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		if x != nil || book.Groups["u:778"].Exp != 0 || Get(rs[accounts[0]], Key(13005, 170123)) != 6 || Get(rs[accounts[0]], Key(13005, 101000)) != 0 {
			return errors.New("rollback leaked")
		}
		return nil
	}))
	var wg sync.WaitGroup
	var ok, refused atomic.Int32
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%4 < 2 {
				s = b
			}
			err := tx(s, func(rs map[string]*storage.Role) error { return donate(rs, i%2, 1) })
			if err == nil {
				ok.Add(1)
			} else if IsRefusal(err) {
				refused.Add(1)
			} else {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(err)
	}
	if ok.Load() != 12 || refused.Load() != 12 {
		t.Fatalf("success/refuse %d/%d", ok.Load(), refused.Load())
	}
	check := func(rs map[string]*storage.Role) error {
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		g := book.Groups["u:778"]
		if g.Exp != 1200 || g.Level != 3 {
			return fmt.Errorf("boat %+v", g)
		}
		for _, account := range accounts[:2] {
			r := rs[account]
			x, err := e.wonderDonationState(r)
			if err != nil {
				return err
			}
			if x.Total != 6 || x.Seq != 6 || x.Used != 3 || x.Exp != 600 || x.Reward != 9 || Get(r, Key(13005, 170123)) != 0 || Get(r, Key(13005, 101000)) != 9 {
				return fmt.Errorf("receipt/assets %+v", x)
			}
		}
		return nil
	}
	must(tx(a, check))
	c := open()
	defer c.Close()
	must(tx(c, check))
	// Mixed double/normal rows must retain one flag per award, and solo groups are valid.
	must(tx(c, func(rs map[string]*storage.Role) error {
		out, _, err := e.WonderlandDonate(rs[world], rs[accounts[2]], rs, 4)
		if err != nil {
			return err
		}
		award := out.(map[string]any)["awardData"].(map[string]any)
		if !reflect.DeepEqual(award["counts"], []int64{2, 2, 2, 1}) || !reflect.DeepEqual(award["showFlag"], []int64{8, 8, 8, 0}) {
			return fmt.Errorf("mixed award %+v", award)
		}
		return nil
	}))
	// Day rollover resets only daily double quota, preserving period contribution.
	now += 86400
	must(tx(c, func(rs map[string]*storage.Role) error {
		if err := donate(rs, 2, 1); err != nil {
			return err
		}
		x, err := e.wonderDonationState(rs[accounts[2]])
		if err != nil {
			return err
		}
		if x.Total != 5 || x.Used != 1 || x.Reward != 9 {
			return fmt.Errorf("day reset %+v", x)
		}
		return nil
	}))
	// Upgrade projections, actual damage, roster, and rank use the same scaled power.
	must(tx(c, func(rs map[string]*storage.Role) error {
		r := rs[accounts[0]]
		base, err := e.wonderBattlePower(r)
		if err != nil {
			return err
		}
		want, err := e.wonderBoatScale(base, 3)
		if err != nil {
			return err
		}
		out, err := e.WonderlandFoundation(rs[world], r, "getUserData", 819)
		if err != nil {
			return err
		}
		if out.(map[string]any)["userData"].(map[string]any)["power"] != want {
			return errors.New("foundation power")
		}
		roster, err := e.WonderlandRoster(rs[world], r, rs, 819, 0, nil)
		if err != nil {
			return err
		}
		for _, row := range roster.(map[string]any)["userData"].([]map[string]any) {
			if row["power"] != want {
				return errors.New("roster power")
			}
		}
		ranks, err := e.wonderRanks(rs[world], r, rs)
		if err != nil {
			return err
		}
		if len(ranks.Members[778]) != 2 {
			return errors.New("rank member count")
		}
		for _, member := range ranks.Members[778] {
			if member.Power != want || member.UnionData.BoatLevel != 3 {
				return errors.New("rank scaled power")
			}
		}
		guard := &WonderlandGuardian{HP: want * 3, Finder: r.ID}
		damage, err := e.wonderApplyAssistedAttack(rs[world], r, guard, nil)
		if err != nil {
			return err
		}
		if damage != want {
			return fmt.Errorf("damage %d want %d", damage, want)
		}
		return nil
	}))
	// Invalid quantities, identity/server mismatches and leave state refuse atomically.
	for _, n := range []int64{-1, 0, 101} {
		if err := tx(c, func(rs map[string]*storage.Role) error { return donate(rs, 2, n) }); !IsRefusal(err) {
			t.Fatalf("quantity %d: %v", n, err)
		}
	}
	for _, kind := range []string{"server", "identity", "leave", "group-server", "receipt"} {
		err := tx(c, func(rs map[string]*storage.Role) error {
			r := rs[accounts[2]]
			switch kind {
			case "server":
				r.Set(1061, 2)
			case "identity":
				r.ID++
			case "leave":
				u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
				u.Entered = false
				_ = writePrivate(r, wonderUserKey, u)
			case "group-server":
				book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
				u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
				book.Groups[u.Group].Server = 0
				_ = writePrivate(rs[world], wonderWorldKey, book)
			case "receipt":
				x, _ := e.wonderDonationState(r)
				x.Reward = 999
				_ = writePrivate(r, wonderDonateKey, x)
			}
			return donate(rs, 2, 1)
		})
		if !IsRefusal(err) {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	// Final fractional progress caps at the last authored threshold; further feeds refuse.
	must(tx(c, func(rs map[string]*storage.Role) error {
		r := rs[accounts[2]]
		u, _ := readPrivate[*WonderlandUser](r, wonderUserKey)
		book, _ := readPrivate[*WonderlandWorld](rs[world], wonderWorldKey)
		g := book.Groups[u.Group]
		g.Exp = 20650
		g.Level = 24
		_ = writePrivate(rs[world], wonderWorldKey, book)
		out, _, err := e.WonderlandDonate(rs[world], r, rs, 1)
		if err != nil {
			return err
		}
		if out.(map[string]any)["addExp"] != int64(50) {
			return errors.New("cap mismatch")
		}
		return nil
	}))
	if err := tx(c, func(rs map[string]*storage.Role) error { return donate(rs, 2, 1) }); !IsRefusal(err) {
		t.Fatal("full boat", err)
	}
	// A new period does not carry quota or contribution receipts.
	now += 7 * 86400
	must(tx(c, func(rs map[string]*storage.Role) error {
		x, err := e.wonderDonationState(rs[accounts[0]])
		if err != nil {
			return err
		}
		if x.Total != 0 || x.Used != 0 {
			return errors.New("period carry")
		}
		return nil
	}))
	t.Logf("dualStore=%t successful=12 refused=12 boatExp=1200 level=3 reward=18 rollback/reopen/day/cap verified", a != b)
}

func TestWonderlandDonateScaleBoundaries(t *testing.T) {
	e := teamPveTestEngine(t)
	for exp, level := range map[int64]int64{0: 1, 599: 1, 600: 2, 1099: 2, 1100: 3, 20700: 25} {
		got, max, err := e.wonderBoatLevel(exp)
		if err != nil || got != level || max != 20700 {
			t.Fatalf("%d %d %d %v", exp, got, max, err)
		}
	}
	for _, exp := range []int64{-1, 20701} {
		if _, _, err := e.wonderBoatLevel(exp); !IsRefusal(err) {
			t.Fatal(exp, err)
		}
	}
	for _, level := range []int64{1, 3, 25} {
		if got, err := e.wonderBoatScale(0, level); err != nil || got != 0 {
			t.Fatal(got, err)
		}
	}
	if got, err := e.wonderBoatScale(9007199254740991, 1); err != nil || got != 9007199254740991 {
		t.Fatal(got, err)
	}
	if _, err := e.wonderBoatScale(9007199254740991, 25); !IsRefusal(err) {
		t.Fatal("overflow", err)
	}
	r := teamPveTestRole(t, e, 999, "zero")
	r.Set(Key(1024, 1), 0)
	r.Set(5015, 1)
	if _, err := e.wonderBattlePower(r); !IsRefusal(err) {
		t.Fatal("empty formation still refuses", err)
	}
}
