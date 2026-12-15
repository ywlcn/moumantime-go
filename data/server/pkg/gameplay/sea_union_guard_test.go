package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestSeaUnionGuardLifecycleAndCargo(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	call := func(actorIsCaptain bool, op string, extra gameconfig.Row) error {
		actor := d
		if actorIsCaptain {
			actor = c
		}
		args := gameconfig.Row{"uuid": uuid}
		for k, v := range extra {
			args[k] = v
		}
		_, err := e.SeaUnion(w, u, actor, d, op, args)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	deny := func(err error) {
		t.Helper()
		if !IsRefusal(err) {
			t.Fatalf("expected refusal: %v", err)
		}
	}
	must(call(true, "setFellowReward", gameconfig.Row{"slotIds": []int64{2, 3}}))
	deny(call(false, "inviteGuard", gameconfig.Row{"targetPlayerId": d.ID}))
	invite := func(kind int64) {
		must(call(true, "inviteGuard", gameconfig.Row{"targetPlayerId": d.ID, "fellowType": kind}))
	}
	invite(0)
	deny(call(true, "acceptGuard", nil))
	must(call(false, "refuseGuard", nil))
	deny(call(false, "acceptGuard", nil))
	invite(0)
	must(call(true, "cancelInviteGuard", nil))
	deny(call(false, "acceptGuard", nil))
	invite(0)
	now = now.Add(time.Hour + time.Second)
	deny(call(false, "acceptGuard", nil))
	// A successful refresh persists expiry before the next invitation.
	_, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
	must(err)
	invite(0)
	must(call(false, "acceptGuard", nil))
	deny(call(false, "acceptGuard", nil))
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	if f.Guard != d.ID || f.defenderID() != d.ID || len(f.Defense.Giants) == 0 {
		t.Fatal("guard army missing")
	}
	if len(f.List[0].Members) != 2 || len(f.List[1].Members) != 1 || len(f.List[2].Members) != 1 {
		t.Fatal("fellow cargo memberships missing")
	}
	now = now.Add(4 * time.Hour)
	_, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
	must(err)
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f = fleets[55]
	want, got := map[int64]int64{}, map[int64]int64{}
	for _, slot := range f.List {
		if len(slot.Members) > 0 {
			for i, id := range slot.AwardData.IDs {
				want[id] += slot.AwardData.Counts[i]
			}
		}
	}
	for _, share := range f.Shares {
		for i, id := range share.IDs {
			got[id] += share.Counts[i]
		}
	}
	for id, n := range want {
		if got[id] != n {
			t.Fatalf("cargo conservation %d: %d != %d", id, got[id], n)
		}
	}
	if len(f.Shares[d.ID].IDs) == 0 {
		t.Fatal("fellow no reward")
	}
	deny(call(true, "setFellowReward", gameconfig.Row{"slotIds": []int64{3, 4}}))
	now = now.Add(7 * time.Hour)
	must(call(false, "getUnionReward", gameconfig.Row{"slotId": 1}))
	before := egyptAutoClone(d)
	must(call(false, "getUnionReward", gameconfig.Row{"slotId": 2}))
	for k, v := range before.Attributes {
		if d.Attributes[k] != v {
			t.Fatal("duplicate multi-slot reward")
		}
	}
}
func TestSeaUnionGuardDepartureAndFollower(t *testing.T) {
	for _, kind := range []int64{0, 1} {
		t.Run(string(rune('0'+kind)), func(t *testing.T) {
			e, w, u, c, d := seaUnionFixture(t)
			out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
			if err != nil {
				t.Fatal(err)
			}
			uuid := out.(map[string]any)["uuid"].(string)
			for _, op := range []string{"setFellowReward", "inviteGuard", "acceptGuard"} {
				actor := c
				if op == "acceptGuard" {
					actor = d
				}
				_, err = e.SeaUnion(w, u, actor, d, op, gameconfig.Row{"uuid": uuid, "slotIds": []int64{2, 3}, "targetPlayerId": d.ID, "fellowType": kind})
				if err != nil {
					t.Fatal(op, err)
				}
			}
			fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
			f := fleets[55]
			expected := c.ID
			if kind == 0 {
				expected = d.ID
			}
			if f.defenderID() != expected {
				t.Fatal("wrong defender")
			}
			reg, _ := ReadUnions(u)
			delete(reg.Guilds[55].Members, d.ID)
			if err = writePrivate(u, "unions", reg); err != nil {
				t.Fatal(err)
			}
			_, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
			if err != nil {
				t.Fatal(err)
			}
			fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
			f = fleets[55]
			if f.Guard != 0 || f.has(d.ID) || len(f.Defense.Giants) == 0 || f.defenderID() != c.ID {
				t.Fatal("departed guard not restored to captain")
			}
		})
	}
}

func TestSeaUnionGuardMySQLConcurrentAcceptance(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	nonce := time.Now().UnixNano() % 1000000000000
	reg, _ := ReadUnions(u)
	g := reg.Guilds[55]
	for _, r := range []*storage.Role{c, d} {
		old := r.ID
		member := g.Members[old]
		delete(g.Members, old)
		r.ID += nonce
		r.Account += fmt.Sprint(nonce)
		member.ID = r.ID
		member.Account = r.Account
		g.Members[r.ID] = member
	}
	g.Leader = c.ID
	w.Account += fmt.Sprint(nonce)
	u.Account += fmt.Sprint(nonce)
	w.ID += nonce
	u.ID += nonce
	if err := writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	for _, op := range []string{"setFellowReward", "inviteGuard"} {
		_, err = e.SeaUnion(w, u, c, d, op, gameconfig.Row{"uuid": uuid, "slotIds": []int64{2, 3}, "targetPlayerId": d.ID, "fellowType": int64(0)})
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg != "" {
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
	if cfg != "" {
		b = open()
		defer b.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range []*storage.Role{w, u, c, d} {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	call := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(roles map[string]*storage.Role) error {
			_, err := e.SeaUnion(roles[w.Account], roles[u.Account], roles[d.Account], nil, "acceptGuard", gameconfig.Row{"uuid": uuid})
			if err != nil {
				return err
			}
			if abort {
				return errors.New("injected commit rollback")
			}
			return nil
		})
		return err
	}
	if err = call(a, true); err == nil || IsRefusal(err) {
		t.Fatal("did not reach rollback", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- call(s, false) }()
	}
	wg.Wait()
	close(ch)
	count := 0
	for err := range ch {
		if err == nil {
			count++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatal("accept not exactly once", count)
	}
	reopened := open()
	defer reopened.Close()
	world, err := reopened.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](world, seaUnionKey)
	if err != nil {
		t.Fatal(err)
	}
	f := fleets[55]
	if f.Guard != d.ID || f.InvitedGuard != 0 || f.defenderID() != d.ID {
		t.Fatal("accept not durable")
	}
	times, err := readPrivate[map[int64]int64](world, seaUnionGuardTimesKey)
	if err != nil || times[d.ID] != e.Sec()*1000 {
		t.Fatal("cooldown not durable", err)
	}
	for _, slot := range f.List {
		n := 0
		for _, id := range slot.Members {
			if id == d.ID {
				n++
			}
		}
		if n > 1 {
			t.Fatal("duplicate member")
		}
	}
}

func TestSeaUnionGuardBattleAndCaptainReassignment(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	// Existing fleets from the prior release only have Defense; accepting a guard must preserve it.
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	f.CaptainDefense.Giants = nil
	if err = writePrivate(w, seaUnionKey, fleets); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"setFellowReward", "inviteGuard", "acceptGuard"} {
		actor := c
		if op == "acceptGuard" {
			actor = d
		}
		_, err = e.SeaUnion(w, u, actor, d, op, gameconfig.Row{"uuid": uuid, "slotIds": []int64{2, 3}, "targetPlayerId": d.ID, "fellowType": int64(0)})
		if err != nil {
			t.Fatal(op, err)
		}
	}
	reg, _ := ReadUnions(u)
	g := reg.Guilds[55]
	delete(g.Members, c.ID)
	g.Members[21] = UnionMember{ID: 21, Account: "replacement-member-fixture", Joined: e.Sec() - 172800}
	next := egyptAutoClone(c)
	next.ID = 3
	next.Account = g.Members[3].Account
	g.Leader = next.ID
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	_, err = e.SeaUnion(w, u, next, next, "appointCaptain", gameconfig.Row{"targetPlayerId": next.ID})
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f = fleets[55]
	if f.Guard != d.ID || f.defenderID() != d.ID || !f.has(d.ID) {
		t.Fatal("reassign lost guard")
	}
	attacker := egyptAutoClone(d)
	attacker.ID = 500
	attacker.Account = "guard-attacker"
	attacker.Set(Key(10022, 102001), 1000000000)
	attacker.Set(Key(11022, 102001), 1000000000)
	now = now.Add(4 * time.Hour)
	_, err = e.SeaUnionFight(w, u, attacker, d, gameconfig.Row{"uuid": uuid, "unionId": int64(55), "targetPlayerId": d.ID, "teamType": int64(9)})
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f = fleets[55]
	want, got := map[int64]int64{}, map[int64]int64{}
	for _, slot := range f.List {
		if len(slot.Members) > 0 {
			for i, id := range slot.AwardData.IDs {
				want[id] += slot.AwardData.Counts[i]
			}
		}
	}
	for _, share := range f.Shares {
		for i, id := range share.IDs {
			got[id] += share.Counts[i]
		}
	}
	for id, n := range want {
		if got[id] != n {
			t.Fatalf("battle cargo shares lost: %d %d %d", id, got[id], n)
		}
	}
	if len(f.Battles) != 1 || len(f.Shares[d.ID].IDs) == 0 {
		t.Fatal("actual guard battle not retained")
	}
}

func TestSeaUnionGuardSnapshotBonusesPersist(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f := fleets[55]
	f.Defense.Skills = []battle.ExtraSkill{{Tid: 100, Passive: true}}
	f.DefensePassive = []bool{true}
	f.CaptainDefense.Skills = f.Defense.Skills
	f.CaptainPassive = f.DefensePassive
	f.DefenseBonuses = map[int64]int64{103: 123}
	f.DefenseEnemyBonuses = map[int64]int64{104: 456}
	f.CaptainBonuses = f.DefenseBonuses
	f.CaptainEnemyBonuses = f.DefenseEnemyBonuses
	if err = writePrivate(w, seaUnionKey, fleets); err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f = fleets[55]
	reg, _ := ReadUnions(u)
	if err = e.seaUnionDepart(f, reg.Guilds[55]); err != nil {
		t.Fatal(err)
	}
	if f.Defense.Bonuses[103] != 123 || f.Defense.EnemyBonuses[104] != 456 || len(f.Defense.Skills) == 0 || !f.Defense.Skills[0].Passive {
		t.Fatal("battle modifiers lost after JSON reload")
	}
	for _, op := range []string{"setFellowReward", "inviteGuard", "acceptGuard"} {
		actor := c
		if op == "acceptGuard" {
			actor = d
		}
		_, err = e.SeaUnion(w, u, actor, d, op, gameconfig.Row{"uuid": uuid, "slotIds": []int64{2, 3}, "targetPlayerId": d.ID, "fellowType": int64(0)})
		if err != nil {
			t.Fatal(op, err)
		}
	}
	delete(reg.Guilds[55].Members, d.ID)
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	_, err = e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	f = fleets[55]
	if err = e.seaUnionDepart(f, reg.Guilds[55]); err != nil {
		t.Fatal(err)
	}
	if f.Defense.Bonuses[103] != 123 || f.Defense.EnemyBonuses[104] != 456 || len(f.Defense.Skills) == 0 || !f.Defense.Skills[0].Passive {
		t.Fatal("captain modifiers not restored")
	}
}
