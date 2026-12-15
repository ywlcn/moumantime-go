package progression

import (
	"encoding/json"
	"errors"
	"reflect"
	"shiguang/game/message"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

// Isolate all domains: upstream fixtures isolate world/accounts, but chat also
// derives keys from the server and guild. Never use their fixed 1/100 room.
func itemsReady(t *testing.T) *mobeiFixture {
	f := newMobeiFixture(t)
	ns := int64(1000000000000) + f.actors[0].ID*10
	for i, a := range f.actors {
		server := ns
		if i == 4 {
			server++
		}
		r, err := f.a.Transaction(a.Account, func() *storage.Role { return a }, func(r *storage.Role) error {
			r.Set(1061, server)
			r.Set(1052, gameplay.Get(r, 1052)+ns)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		f.actors[i] = r
		other, err := f.b.LoadOrCreate(a.Account, func() *storage.Role { return r })
		if err != nil || gameplay.Get(other, 1061) != server || gameplay.Get(other, 1052) <= ns {
			t.Fatal("fixture Store namespace mismatch", err)
		}
	}
	_, err := f.a.Transaction(f.unions, f.initU, func(r *storage.Role) error {
		var reg gameplay.UnionRegistry
		if err := json.Unmarshal(r.Data["unions"], &reg); err != nil {
			return err
		}
		guilds := map[int64]*gameplay.UnionData{}
		for id, g := range reg.Guilds {
			g.ID = id + ns
			guilds[g.ID] = g
		}
		reg.Guilds = guilds
		b, err := json.Marshal(reg)
		r.Data["unions"] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	room, err := f.e.ChatScope(f.actors[0], "2-")
	if err != nil || room == "\x00chat/1/2/100" {
		t.Fatal("unisolated chat fixture", err)
	}
	t.Logf("isolated world=%q server=%d guild=%d chat=%q", f.world, ns, gameplay.Get(f.actors[0], 1052), room)
	for i := 0; i < 3; i++ {
		slot := 101
		if i == 1 {
			slot = 102
		}
		okMobei(t, f.call(f.ra, f.session(i), "join", map[string]any{"slotTid": slot}))
	}
	f.now = f.now.Add(7 * time.Hour)
	return f
}

func itemsStock(t *testing.T, f *mobeiFixture, i int, tid, n int64) {
	t.Helper()
	_, err := f.a.Transaction(f.actors[i].Account, func() *storage.Role { return f.actors[i] }, func(r *storage.Role) error { r.Set(gameplay.Key(13005, tid), n); return nil })
	if err != nil {
		t.Fatal(err)
	}
}
func itemsUse(t *testing.T, f *mobeiFixture, i int, tid int64) message.Result {
	t.Helper()
	return f.call(f.ra, f.session(i), "useItem", map[string]any{"type": tid})
}
func itemsCount(t *testing.T, f *mobeiFixture, i int, tid int64) int64 {
	return gameplay.Get(combatRole(t, f, i), gameplay.Key(13005, tid))
}
func itemsDay(t *testing.T, f *mobeiFixture) *gameplay.MobeiDay {
	for _, d := range combatWorld(t, f).Days {
		return d
	}
	t.Fatal("missing day")
	return nil
}
func itemsReport(t *testing.T, r message.Result) battle.Report {
	t.Helper()
	okMobei(t, r)
	out := r.Response.Data.(map[string]any)
	res := out["result"].(gameplay.MobeiOutcome)
	var report battle.Report
	if err := json.Unmarshal([]byte(res.Report), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestMobeiItemsRevealPrivateAndInventory(t *testing.T) {
	f := itemsReady(t)
	a, b := f.session(0), f.session(1)
	if itemsUse(t, f, 0, 141101).Response.Code == nil {
		t.Fatal("missing reveal inventory accepted")
	}
	itemsStock(t, f, 0, 141101, 2)
	r := itemsUse(t, f, 0, 141101)
	okMobei(t, r)
	p := r.Response.Data.(map[string]any)["playerInfo"].(gameplay.MobeiPlayer)
	if p.PlayerID != f.actors[2].ID || itemsCount(t, f, 0, 141101) != 1 || gameplay.Get(combatRole(t, f, 0), gameplay.Key(10152, p.PlayerID)) != 1 {
		t.Fatal("reveal not persisted/charged", p)
	}
	if itemsUse(t, f, 0, 141101).Response.Code == nil || itemsCount(t, f, 0, 141101) != 1 {
		t.Fatal("no target spent")
	}
	r = f.call(f.reopen(), a, "enter", nil)
	okMobei(t, r)
	if r.Response.Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer)[0].PlayerID != p.PlayerID {
		t.Fatal("reopen lost reveal")
	}
	r = f.call(f.rb, b, "enter", nil)
	okMobei(t, r)
	if r.Response.Data.(map[string]any)["playerList"].([]gameplay.MobeiPlayer)[0].PlayerID != 0 {
		t.Fatal("personal reveal leaked")
	}
	for _, v := range []any{nil, map[string]any{"type": 1}, map[string]any{"type": "141101"}, map[string]any{"type": 141101, "extra": 1}} {
		if f.call(f.ra, a, "useItem", v).Response.Code == nil {
			t.Fatal("bad args accepted", v)
		}
	}
	f.now = f.now.Add(24 * time.Hour)
	if itemsUse(t, f, 0, 141101).Response.Code == nil || itemsCount(t, f, 0, 141101) != 1 {
		t.Fatal("new day/prepare spent")
	}
}

func TestMobeiItemsDebuffRealEngineAndCap(t *testing.T) {
	f := itemsReady(t)
	a := f.session(0)
	// A qualified non-rostered ally can apply target debuffs.
	combatEdit(t, f, func(d *gameplay.MobeiDay) {
		delete(d.Unions[gameplay.Get(f.actors[0], 1052)].Players, f.actors[1].ID)
		delete(d.Combat.Teams, f.actors[1].ID)
	})
	if itemsUse(t, f, 1, 141102).Response.Code == nil {
		t.Fatal("missing debuff inventory accepted")
	}
	base := itemsDay(t, f).Combat.Teams[f.actors[2].ID].Team
	hp := itemsDay(t, f).Unions[gameplay.Get(f.actors[2], 1052)].Players[f.actors[2].ID].CurHP
	okMobei(t, f.call(f.ra, a, "fight", map[string]any{"slotTid": 101}))
	itemsStock(t, f, 1, 141102, 4)
	r := itemsUse(t, f, 1, 141102)
	okMobei(t, r)
	if r.Response.Data.(map[string]any)["playerInfo"].(gameplay.MobeiPlayer).PlayerID != 0 {
		t.Fatal("debuff revealed identity")
	}
	if itemsDay(t, f).Unions[gameplay.Get(f.actors[2], 1052)].Players[f.actors[2].ID].CurHP != hp {
		t.Fatal("using debuff damaged target")
	}
	if f.call(f.ra, a, "fightConfirm", map[string]any{"action": 2}).Response.Code == nil {
		t.Fatal("old preview accepted")
	}
	r = f.call(f.ra, a, "fight", map[string]any{"slotTid": 101})
	rep := itemsReport(t, r)
	if rep.Fighters[1].Attack != max(int64(1), base.Attack*900/1000) || rep.Fighters[1].MaxHP != max(int64(1), base.MaxHP*900/1000) {
		t.Fatal("debuff not in actual report")
	}
	okMobei(t, f.call(f.ra, a, "fightConfirm", map[string]any{"action": 1}))
	for i := 0; i < 2; i++ {
		okMobei(t, itemsUse(t, f, 1, 141102))
	}
	if itemsUse(t, f, 1, 141102).Response.Code == nil || itemsCount(t, f, 1, 141102) != 1 {
		t.Fatal("debuff cap spent")
	}
	r = f.call(f.reopen(), a, "fight", map[string]any{"slotTid": 101})
	rep = itemsReport(t, r)
	if rep.Fighters[1].Attack != max(int64(1), base.Attack*700/1000) {
		t.Fatal("three persistent layers lost")
	}
	okMobei(t, f.call(f.ra, a, "fightConfirm", map[string]any{"action": 2}))
	// A commit does not consume the day's defense debuff stack.
	list := itemsDay(t, f).Unions[gameplay.Get(f.actors[2], 1052)].Players[f.actors[2].ID].BuffList
	b, _ := json.Marshal(list)
	var rows []map[string]int64
	json.Unmarshal(b, &rows)
	if len(rows) != 1 || rows[0]["count"] != 3 {
		t.Fatal("defense stack consumed", rows)
	}
}

func TestMobeiItemsSelfBuffPreviewCommitAndDay(t *testing.T) {
	f := itemsReady(t)
	s := f.session(0)
	if itemsUse(t, f, 0, 141103).Response.Code == nil {
		t.Fatal("missing self inventory accepted")
	}
	itemsStock(t, f, 0, 141103, 4)
	for i := int64(1); i <= 3; i++ {
		r := itemsUse(t, f, 0, 141103)
		okMobei(t, r)
		if len(r.Response.Data.(map[string]any)["playerInfo"].(map[string]any)) != 0 || gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != i {
			t.Fatal("self DTO or DT")
		}
	}
	if itemsUse(t, f, 0, 141103).Response.Code == nil || itemsCount(t, f, 0, 141103) != 1 {
		t.Fatal("self cap spent")
	}
	base := itemsDay(t, f).Combat.Teams[f.actors[0].ID].Team
	rep := itemsReport(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	if rep.Fighters[0].Attack != max(int64(1), base.Attack*1100/1000) || rep.Fighters[0].MaxHP != max(int64(1), base.MaxHP*1100/1000) {
		t.Fatal("self buff stacks magnitudes or not applied")
	}
	okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 1}))
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 3 {
		t.Fatal("cancel spent buff")
	}
	okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
	okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 2}))
	okMobei(t, f.call(f.reopen(), s, "fightConfirm", map[string]any{"action": 2}))
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 2 {
		t.Fatal("confirm duplicate spent buff")
	}
	if itemsUse(t, f, 0, 141103).Response.Code == nil || itemsCount(t, f, 0, 141103) != 1 {
		t.Fatal("fight+buff cap")
	}
	f.now = f.now.Add(24 * time.Hour)
	okMobei(t, f.call(f.ra, s, "getGroupInfo", nil))
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 0 {
		t.Fatal("new day stale buff")
	}
}

func TestMobeiItemsAtomicRaceRollbackAndReport(t *testing.T) {
	f := itemsReady(t)
	itemsStock(t, f, 0, 141101, 1)
	var wg sync.WaitGroup
	out := make(chan message.Result, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := f.ra
			if i == 1 {
				reg = f.rb
			}
			r, e := reg.Dispatch(f.session(0), proto.Request{Sequence: 1, Module: "mobei", Operation: "useItem", Data: map[string]any{"type": 141101}})
			out <- r
			errs <- e
		}(i)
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
	if success != 1 || itemsCount(t, f, 0, 141101) != 0 {
		t.Fatal("double item charge", success)
	}
	if f.call(f.ra, f.session(1), "report", map[string]any{"slotTid": 101}).Response.Code == nil {
		t.Fatal("hidden report accepted")
	}
	room, err := f.e.ChatScope(combatRole(t, f, 0), "2-")
	if err != nil {
		t.Fatal(err)
	}
	inits := map[string]func() *storage.Role{f.world: func() *storage.Role {
		return &storage.Role{Account: f.world, ID: 9000000026100, Attributes: map[string]any{}}
	}, f.unions: f.initU, room: func() *storage.Role { return gameplay.ChatInitial(room) }}
	for _, r := range f.actors {
		inits[r.Account] = func() *storage.Role { return r }
	}
	before := combatWorld(t, f)
	_, err = f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		if _, _, e := f.e.MobeiSignup(rs[f.world], rs[f.unions], rs[f.actors[0].Account], rs, "report", 101); e != nil {
			return e
		}
		return errors.New("forced report rollback")
	})
	if err == nil {
		t.Fatal("rollback expected")
	}
	if !reflect.DeepEqual(before, combatWorld(t, f)) {
		t.Fatal("rollback changed world")
	}
	chat, err := f.a.LoadOrCreate(room, func() *storage.Role { return gameplay.ChatInitial(room) })
	if err != nil {
		t.Fatal(err)
	}
	msgs, _, err := gameplay.ChatRead(chat, 0)
	if err != nil || len(msgs) != 0 {
		t.Fatal("partial message committed", err)
	}
	r := f.call(f.reopen(), f.session(0), "report", map[string]any{"slotTid": 101})
	okMobei(t, r)
	chat, err = f.b.LoadOrCreate(room, func() *storage.Role { return gameplay.ChatInitial(room) })
	if err != nil {
		t.Fatal(err)
	}
	msgs, _, err = gameplay.ChatRead(chat, 0)
	if err != nil || len(msgs) != 1 || msgs[0].SenderID != f.actors[0].ID || msgs[0].ContentType != 1 {
		t.Fatal("real report absent", msgs, err)
	}
	if f.call(f.ra, f.session(0), "report", map[string]any{"slotTid": 101}).Response.Code == nil {
		t.Fatal("report cooldown ignored")
	}
	itemsStock(t, f, 1, 141102, 1)
	before = combatWorld(t, f)
	_, err = f.a.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		if _, _, e := f.e.MobeiSignup(rs[f.world], rs[f.unions], rs[f.actors[1].Account], rs, "useItem", 141102); e != nil {
			return e
		}
		return errors.New("forced item rollback")
	})
	if err == nil || !reflect.DeepEqual(before, combatWorld(t, f)) || itemsCount(t, f, 1, 141102) != 1 {
		t.Fatal("partial item committed")
	}
	okMobei(t, f.call(f.reopen(), f.session(1), "useItem", map[string]any{"type": 141102}))
}

func TestMobeiItemsDirectCommitAndPendingGuard(t *testing.T) {
	f := itemsReady(t)
	s := f.session(0)
	itemsStock(t, f, 0, 141103, 2)
	okMobei(t, itemsUse(t, f, 0, 141103))
	for i := 0; i < 10; i++ {
		okMobei(t, f.call(f.ra, s, "fight", map[string]any{"slotTid": 101}))
		if i == 0 && (itemsUse(t, f, 0, 141103).Response.Code == nil || itemsCount(t, f, 0, 141103) != 1) {
			t.Fatal("pending preview allowed a paid buff mutation")
		}
		okMobei(t, f.call(f.ra, s, "fightConfirm", map[string]any{"action": 1}))
		if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 1 {
			t.Fatal("preview/cancel consumed buff")
		}
	}
	base := itemsDay(t, f).Combat.Teams[f.actors[0].ID].Team
	r := f.call(f.ra, s, "fight", map[string]any{"slotTid": 101})
	rep := itemsReport(t, r)
	if rep.Fighters[0].Attack != max(int64(1), base.Attack*1100/1000) {
		t.Fatal("direct report missed paid buff")
	}
	if gameplay.Get(combatRole(t, f, 0), gameplay.Key(5152, 141103)) != 0 || gameplay.Get(combatRole(t, f, 0), 4152) != 1 {
		t.Fatal("direct commit did not consume exactly one")
	}
	okMobei(t, f.call(f.reopen(), s, "fight", map[string]any{"slotTid": 101}))
	if gameplay.Get(combatRole(t, f, 0), 4152) != 1 {
		t.Fatal("direct retry committed twice")
	}
}

func TestMobeiItemsChangedIdentityCannotLeakReport(t *testing.T) {
	f := itemsReady(t)
	itemsStock(t, f, 0, 141101, 1)
	okMobei(t, itemsUse(t, f, 0, 141101))
	room, err := f.e.ChatScope(combatRole(t, f, 0), "2-")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.a.Transaction(f.actors[2].Account, func() *storage.Role { return f.actors[2] }, func(r *storage.Role) error { r.Set(1061, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if f.call(f.reopen(), f.session(0), "report", map[string]any{"slotTid": 101}).Response.Code == nil {
		t.Fatal("changed target reported")
	}
	chat, err := f.b.LoadOrCreate(room, func() *storage.Role { return gameplay.ChatInitial(room) })
	if err != nil {
		t.Fatal(err)
	}
	msgs, _, err := gameplay.ChatRead(chat, 0)
	if err != nil || len(msgs) != 0 {
		t.Fatal("refusal leaked report", err)
	}
	itemsStock(t, f, 0, 141102, 1)
	if itemsUse(t, f, 0, 141102).Response.Code == nil || itemsCount(t, f, 0, 141102) != 1 {
		t.Fatal("changed target charged debuff")
	}
}
