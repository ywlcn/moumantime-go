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

func TestSeaUnionTimerMixedInvalidManifest(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	if _, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal(err)
	}
	fs, _ := SeaUnionSnapshot(w)
	raw, _ := json.Marshal(fs[55])
	bad := new(SeaUnionFleet)
	json.Unmarshal(raw, bad)
	bad.UUID = "bad-manifest"
	bad.List[0].AwardData.Counts = nil
	fs[-1] = bad
	if err := writePrivate(w, seaUnionKey, fs); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(bad)
	now := e.Now().Add(time.Duration(e.Config.Constants.N("SEA_TRADE_SIGN_TIME"))*time.Second + time.Second)
	e.Now = func() time.Time { return now }
	if err := e.AdvanceSeaUnionFleets(w, u); err != nil {
		t.Fatal(err)
	}
	fs, _ = SeaUnionSnapshot(w)
	after, _ := json.Marshal(fs[-1])
	if string(before) != string(after) {
		t.Fatal("refused fleet retained partial writes")
	}
	if fs[55].StartTime == 0 {
		t.Fatal("valid fleet did not depart")
	}
	if _, err := e.SeaUnionChanges(fs, w, u); err != nil {
		t.Fatal(err)
	}
	if needed, err := e.SeaUnionTimerNeeded(w, u); err != nil || needed {
		t.Fatal("invalid manifest keeps timer writing", err)
	}
}

func TestSeaUnionPushActualChangesAndFreshness(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	call := func(actor, target *storage.Role, op string, args gameconfig.Row) []SeaUnionGuardNotice {
		t.Helper()
		before, err := SeaUnionSnapshot(w)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = e.SeaUnion(w, u, actor, target, op, args); err != nil {
			t.Fatal(err)
		}
		n, err := e.SeaUnionChanges(before, w, u)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	find := func(ns []SeaUnionGuardNotice, account string, op int) *SeaUnionPush {
		t.Helper()
		for _, n := range ns {
			if n.Account == account && n.OpCode == op {
				return n.Data.(*SeaUnionPush)
			}
		}
		t.Fatalf("missing push %d to %s", op, account)
		return nil
	}
	n := call(c, d, "appointCaptain", gameconfig.Row{"targetPlayerId": d.ID})
	p := find(n, d.Account, 200702)
	code, data, err := p.Refresh(w, u, d)
	if err != nil || code != 200702 || data.(map[string]any)["appointPlayerId"] != c.ID {
		t.Fatalf("appointment issuer: %v %v %v", code, data, err)
	}
	fs, _ := SeaUnionSnapshot(w)
	uuid := fs[55].UUID
	if n = call(c, d, "appointCaptain", gameconfig.Row{"targetPlayerId": d.ID}); len(n) != 0 {
		t.Fatal("repeat appointment emitted")
	}
	n = call(c, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": int64(2), "donateCount": int64(1)})
	find(n, d.Account, 200701)
	donation := find(n, d.Account, 200704)
	snapshot := find(n, c.Account, 200706)
	if Get(c, Key(13005, 171001)) != 99 {
		t.Fatal("donation was not charged")
	}
	n = call(c, nil, "donate", gameconfig.Row{"uuid": uuid, "itemId": int64(171001), "count": int64(2)})
	find(n, d.Account, 200704)
	code, data, err = snapshot.Refresh(w, u, c)
	if err != nil || code != 200706 || data.(map[string]any)["shipRsp"].(map[string]any)["myDonateCount"] != int64(3) {
		t.Fatal("stale ship not rebuilt", data, err)
	}
	call(d, nil, "getDonation", gameconfig.Row{"uuid": uuid})
	if code, _, _ := donation.Refresh(w, u, d); code != 0 {
		t.Fatal("collected donation replayed")
	}
	r, _ := ReadUnions(u)
	m := r.Guilds[55].Members[c.ID]
	m.Joined++
	r.Guilds[55].Members[c.ID] = m
	writePrivate(u, "unions", r)
	if code, _, _ := snapshot.Refresh(w, u, c); code != 0 {
		t.Fatal("old membership survived")
	}
	now = now.Add(time.Duration(e.Config.Constants.N("SEA_TRADE_SIGN_TIME"))*time.Second + time.Second)
	before, _ := SeaUnionSnapshot(w)
	if err = e.AdvanceSeaUnionFleets(w, u); err != nil {
		t.Fatal(err)
	}
	n, err = e.SeaUnionChanges(before, w, u)
	if err != nil {
		t.Fatal(err)
	}
	depart := find(n, d.Account, 200703)
	if code, _, err := depart.Refresh(w, u, d); err != nil || code != 200703 {
		t.Fatal("departure missing", err)
	}
	before, _ = SeaUnionSnapshot(w)
	n, err = e.SeaUnionChanges(before, w, u)
	if err != nil || len(n) != 0 {
		t.Fatal("departure replay", err)
	}
	fs, _ = SeaUnionSnapshot(w)
	fs[55].UUID = "new-voyage"
	writePrivate(w, seaUnionKey, fs)
	if code, _, _ := depart.Refresh(w, u, d); code != 0 {
		t.Fatal("old voyage survived")
	}
}

func TestSeaUnionPushFellowAndInvalidTimer(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	for _, op := range []string{"setFellowReward", "inviteGuard"} {
		if _, err = e.SeaUnion(w, u, c, d, op, gameconfig.Row{"uuid": uuid, "slotIds": []int64{2, 3}, "targetPlayerId": d.ID, "fellowType": int64(1)}); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := SeaUnionSnapshot(w)
	if _, err = e.SeaUnion(w, u, d, nil, "acceptGuard", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	n, err := e.SeaUnionChanges(before, w, u)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, notice := range n {
		if notice.OpCode == 200707 {
			found = true
			p := notice.Data.(*SeaUnionPush)
			code, data, err := p.Refresh(w, u, d)
			if err != nil || code != 200707 || len(data.(map[string]any)["list"].([]any)) != 1 {
				t.Fatal("invalid fellow batch", data, err)
			}
		}
	}
	if !found {
		t.Fatal("fellow sync missing")
	}
	now := e.Now().Add(24 * time.Hour)
	e.Now = func() time.Time { return now }
	r, _ := ReadUnions(u)
	delete(r.Guilds, 55)
	writePrivate(u, "unions", r)
	if needed, err := e.SeaUnionTimerNeeded(w, u); needed || err != nil {
		t.Fatal("dissolved union scheduled", err)
	}
}

func TestSeaUnionPushDepartureAtomicReopen(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	nonce := fmt.Sprint(time.Now().UnixNano())
	w.ID += time.Now().UnixNano() % 1000000000000
	u.ID = w.ID + 1
	w.Account += "-push-" + nonce
	u.Account += "-push-" + nonce
	if _, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal(err)
	}
	now := e.Now().Add(time.Duration(e.Config.Constants.N("SEA_TRADE_SIGN_TIME"))*time.Second + time.Second)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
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
	s := open()
	defer s.Close()
	inits := map[string]func() *storage.Role{w.Account: func() *storage.Role { return egyptAutoClone(w) }, u.Account: func() *storage.Role { return egyptAutoClone(u) }}
	call := func(abort bool) (int, error) {
		count := 0
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			before, err := SeaUnionSnapshot(rs[w.Account])
			if err != nil {
				return err
			}
			if err = e.AdvanceSeaUnionFleets(rs[w.Account], rs[u.Account]); err != nil {
				return err
			}
			ns, err := e.SeaUnionChanges(before, rs[w.Account], rs[u.Account])
			if err != nil {
				return err
			}
			for _, n := range ns {
				if n.OpCode == 200703 {
					count++
				}
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		return count, err
	}
	if _, err := call(true); err == nil {
		t.Fatal("rollback absent")
	}
	var wg sync.WaitGroup
	counts := make(chan int, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); n, err := call(false); counts <- n; errs <- err }()
	}
	wg.Wait()
	close(counts)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	total := 0
	for n := range counts {
		total += n
	}
	if total != 20 {
		t.Fatalf("departure notices %d want 20", total)
	}
	reopened := open()
	defer reopened.Close()
	world, err := reopened.LoadOrCreate(w.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := SeaUnionSnapshot(world)
	if err != nil || !fs[55].DepartureNotified || fs[55].StartTime == 0 || len(fs[55].Shares[c.ID].IDs) == 0 {
		t.Fatal("durable departure missing", err)
	}
}
