package progression

import (
	"encoding/json"
	"errors"
	"reflect"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func combatReady(t *testing.T) *mobeiFixture {
	f := newMobeiFixture(t)
	for _, i := range []int{0, 1, 2} {
		slot := 101
		if i == 1 {
			slot = 102
		}
		okMobei(t, f.call(f.ra, f.session(i), "join", map[string]any{"slotTid": slot}))
	}
	f.now = f.now.Add(7 * time.Hour)
	return f
}
func combatRole(t *testing.T, f *mobeiFixture, i int) *storage.Role {
	t.Helper()
	r, err := f.a.LoadOrCreate(f.actors[i].Account, func() *storage.Role { return f.actors[i] })
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func combatWorld(t *testing.T, f *mobeiFixture) *gameplay.MobeiWorld {
	t.Helper()
	r, err := f.a.LoadOrCreate(f.world, func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	})
	if err != nil {
		t.Fatal(err)
	}
	var w gameplay.MobeiWorld
	if err = json.Unmarshal(r.Data[gameplay.MobeiSignupKey], &w); err != nil {
		t.Fatal(err)
	}
	return &w
}
func combatEdit(t *testing.T, f *mobeiFixture, fn func(*gameplay.MobeiDay)) {
	t.Helper()
	_, err := f.a.Transaction(f.world, func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	}, func(r *storage.Role) error {
		var w gameplay.MobeiWorld
		if e := json.Unmarshal(r.Data[gameplay.MobeiSignupKey], &w); e != nil {
			return e
		}
		for _, d := range w.Days {
			fn(d)
		}
		b, e := json.Marshal(w)
		r.Data[gameplay.MobeiSignupKey] = b
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMobeiCombatTenTrialsDirectReceipt(t *testing.T) {
	f := combatReady(t)
	s := f.session(0)
	for i := int64(1); i <= 10; i++ {
		r := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
		okMobei(t, r)
		repeat := f.call(f.rb, s, "fight", map[string]any{"slotTid": 101})
		okMobei(t, repeat)
		raw, _ := json.Marshal(r.Response.Data)
		raw2, _ := json.Marshal(repeat.Response.Data)
		if string(raw) != string(raw2) {
			t.Fatal("preview retry changed")
		}
		if n := gameplay.Get(combatRole(t, f, 0), 11152); n != i {
			t.Fatal("trial count", n, i)
		}
		okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 1}))
	}
	direct := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	okMobei(t, direct)
	again := f.call(f.reopen(), s, "fight", map[string]any{"slotTid": 101})
	okMobei(t, again)
	raw, _ := json.Marshal(direct.Response.Data)
	raw2, _ := json.Marshal(again.Response.Data)
	if string(raw) != string(raw2) {
		t.Fatal("lost-response direct retry changed")
	}
	if gameplay.Get(combatRole(t, f, 0), 4152) != 1 {
		t.Fatal("direct retry consumed twice")
	}
	for i := int64(2); i <= 3; i++ {
		okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 1}))
		okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
		if gameplay.Get(combatRole(t, f, 0), 4152) != i {
			t.Fatal("direct after acknowledgement")
		}
	}
	okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 1}))
	if f.call(f.rb, s, "fight", map[string]any{"slotTid": 101}).Response.Code == nil {
		t.Fatal("pursuit overflow")
	}
}

func TestMobeiCombatConcurrentStaleAndRollback(t *testing.T) {
	f := combatReady(t)
	a, b := f.session(0), f.session(1)
	for _, s := range []*message.Session{a, b} {
		okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	}
	var wg sync.WaitGroup
	out := make(chan message.Result, 2)
	errs := make(chan error, 2)
	for i, s := range []*message.Session{a, b} {
		wg.Add(1)
		go func(i int, s *message.Session) {
			defer wg.Done()
			reg := f.ra
			if i == 1 {
				reg = f.rb
			}
			r, e := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "mobei", Operation: "fightConfirm", Data: map[string]any{"action": 2}})
			out <- r
			errs <- e
		}(i, s)
	}
	wg.Wait()
	close(out)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	success := 0
	for r := range out {
		if r.Response.Code == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("target version accepted two", success)
	}
	// Refresh the losing preview, then abort after the real engine operation.
	loser := 0
	if gameplay.Get(combatRole(t, f, 0), 4152) > 0 {
		loser = 1
	}
	s := f.session(loser)
	okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	before := combatWorld(t, f)
	inits := map[string]func() *storage.Role{f.world: func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	}, f.unions: f.initU}
	for _, r := range f.actors {
		inits[r.Account] = func() *storage.Role { return r }
	}
	_, err := f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		_, _, e := f.e.MobeiSignup(rs[f.world], rs[f.unions], rs[s.Account], rs, "fightConfirm", 2)
		if e != nil {
			return e
		}
		return errors.New("forced combat rollback")
	})
	if err == nil || err.Error() != "forced combat rollback" {
		t.Fatal("rollback expected", err)
	}
	if !reflect.DeepEqual(before, combatWorld(t, f)) {
		t.Fatal("combat rollback changed persistent state")
	}
	okMobei(t, f.call(f.reopen(), s, "fightConfirm", map[string]any{"action": 2}))
}

func TestMobeiCombatHistoricalSettlementAndPrivacy(t *testing.T) {
	f := combatReady(t)
	s := f.session(0)
	entered := f.call(f.ra, s, "enter", nil)
	okMobei(t, entered)
	for _, p := range entered.Response.Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer) {
		if p.PlayerID != 0 {
			t.Fatal("unrevealed identity")
		}
	}
	first := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	okMobei(t, first)
	id := first.Response.Data.(map[string]any)["result"].(gameplay.MobeiOutcome).ReportID
	okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 2}))
	w, err := f.a.LoadOrCreate(f.world, func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := f.a.LoadOrCreate(f.unions, f.initU)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.e.MobeiReplay(w, u, combatRole(t, f, 0), id); err != nil {
		t.Fatal(err)
	}
	if _, err = f.e.MobeiReplay(w, u, combatRole(t, f, 3), id); err == nil {
		t.Fatal("foreign replay")
	}
	if f.call(f.ra, s, "getFightResultList", map[string]any{"playerId": f.actors[2].ID}).Response.Code == nil {
		t.Fatal("enemy private history")
	}
	f.now = f.now.Add(48 * time.Hour) // outside activity: old earned settlement remains claimable.
	settled := f.call(f.reopen(), s, "settleAward", nil)
	okMobei(t, settled)
	if len(settled.Response.Data.(gameplay.MobeiSettlement).Award.IDs) != 1 {
		t.Fatal("historical reward missing")
	}
	if f.call(f.ra, f.session(1), "settleAward", nil).Response.Code == nil {
		t.Fatal("non-fighter got settlement")
	}
	if f.call(f.rb, s, "settleAward", nil).Response.Code == nil {
		t.Fatal("historical duplicate")
	}
}

func TestMobeiCombatPreviewCommit(t *testing.T) {
	f := newMobeiFixture(t)
	s := f.session(0)
	okMobei(t, f.call(f.ra, s, "join", map[string]any{"slotTid": 101}))
	okMobei(t, f.call(f.rb, f.session(2), "join", map[string]any{"slotTid": 101}))
	f.now = f.now.Add(7 * time.Hour)
	okMobei(t, f.call(f.ra, s, "enter", nil))
	first := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	okMobei(t, first)
	data := first.Response.Data.(map[string]any)
	result := data["result"].(gameplay.MobeiOutcome)
	if result.Report == "" || result.ReportID == "" {
		t.Fatal("missing report")
	}
	okMobei(t, f.call(f.rb, s, "fightConfirm", map[string]any{"action": 2}))
	okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 2}))
	okMobei(t, f.call(f.reopen(), s, "getFightResultList", map[string]any{"playerId": s.RoleID}))
	f.now = f.now.Add(6 * time.Hour)
	okMobei(t, f.call(f.ra, s, "settleAward", nil))
	if f.call(f.rb, s, "settleAward", nil).Response.Code == nil {
		t.Fatal("duplicate settlement")
	}
}

func TestMobeiCombatRefreshMigrationBuffs(t *testing.T) {
	f := combatReady(t)
	s := f.session(0)
	// Existing preparation slots may capture real missing data; late combat may not.
	combatEdit(t, f, func(d *gameplay.MobeiDay) { delete(d.Combat.Teams, s.RoleID) })
	if f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}).Response.Code == nil {
		t.Fatal("late snapshot invented")
	}
	f.now = f.now.Add(-time.Hour)
	okMobei(t, f.call(f.ra, s, "join", map[string]any{"slotTid": 101}))
	f.now = f.now.Add(time.Hour)
	_, err := f.a.Transaction(s.Account, func() *storage.Role { return f.actors[0] }, func(r *storage.Role) error { r.Set(gameplay.Key(5152, 141103), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	first := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	okMobei(t, first)
	okMobei(t, f.call(f.rb, s, "fightConfirm", map[string]any{"action": 1}))
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 1 {
		t.Fatal("cancel consumed buff")
	}
	okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	combatEdit(t, f, func(d *gameplay.MobeiDay) { d.Combat.Versions[s.RoleID]++ })
	if f.call(f.rb, s, "fightConfirm", map[string]any{"action": 2}).Response.Code == nil {
		t.Fatal("own version changed preview committed")
	}
	okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	okMobei(t, f.call(f.rb, s, "fightConfirm", map[string]any{"action": 2}))
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 0 {
		t.Fatal("confirmed buff not consumed")
	}
	f.now = f.now.Add(48 * time.Hour)
	s.MobeiView = nil
	if _, err = f.ra.PollPushes(s); err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(combatRole(t, f, 0), 8152) != 1 {
		t.Fatal("historical pending not discovered by idle heartbeat")
	}
	before := combatWorld(t, f)
	if _, err = f.rb.PollPushes(s); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, combatWorld(t, f)) {
		t.Fatal("unchanged idle refresh rewrote world content")
	}
	shared, err := f.a.LoadOrCreate(f.world, func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	})
	if err != nil {
		t.Fatal(err)
	}
	needed, err := f.e.MobeiNeedsRefresh(shared, combatRole(t, f, 0))
	if err != nil || needed {
		t.Fatal("unchanged idle refresh still requires transaction", needed, err)
	}
	okMobei(t, f.call(f.ra, s, "getBaseData", nil))
	if gameplay.Get(combatRole(t, f, 0), 8152) != 1 {
		t.Fatal("base cleared historical award")
	}
	okMobei(t, f.call(f.ra, s, "settleAward", nil))
}

func TestMobeiCombatCheckedAttributeOverflow(t *testing.T) {
	f := combatReady(t)
	s := f.session(0)
	_, err := f.a.Transaction(s.Account, func() *storage.Role { return f.actors[0] }, func(r *storage.Role) error { r.Set(gameplay.Key(5152, 141103), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	combatEdit(t, f, func(d *gameplay.MobeiDay) {
		team := d.Combat.Teams[s.RoleID]
		team.Team.Attack = 9007199254740991
		d.Combat.Teams[s.RoleID] = team
	})
	before := combatWorld(t, f)
	r := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	if r.Response.Code == nil {
		t.Fatal("overflow converted to tiny valid attributes")
	}
	if !reflect.DeepEqual(before, combatWorld(t, f)) {
		t.Fatal("overflow wrote pending or sequence")
	}
	actor := combatRole(t, f, 0)
	if gameplay.Get(actor, 11152) != 0 || gameplay.Get(actor, 4152) != 0 || gameplay.Get(actor, gameplay.Key(5152, 141103)) != 1 {
		t.Fatal("overflow consumed attempt or buff")
	}
}
