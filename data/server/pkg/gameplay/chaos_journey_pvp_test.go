package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChaosJourneyPVPAtomicEncounter(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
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
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	prefix := fmt.Sprintf("chaos-pvp-%d", time.Now().UnixNano())
	world, index := prefix+"-world", prefix+"-presence"
	names := []string{prefix + "-attacker", prefix + "-victim", prefix + "-observer"}
	base := time.Now().UnixMilli() * 100
	inits := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, index: func() *storage.Role {
		return &storage.Role{ID: 9000000000818, Account: index, Attributes: map[string]any{}}
	}}
	for i, name := range names {
		inits[name] = func() *storage.Role {
			r := teamPveTestRole(t, e, base+int64(i), name)
			r.Set(Key(2004, 8022), 1)
			r.Set(Key(1024, 1), 102001)
			r.Set(Key(13005, 176052), 100)
			if i == 0 {
				r.Set(Key(2022, 102001), 300)
			}
			if err := e.Sync(r); err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	call := func(store *storage.Store, name, op string, abort bool) (any, []ChaosJourneyPVPNotice, error) {
		var out any
		var notices []ChaosJourneyPVPNotice
		_, err := store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			target, err := e.ChaosPVPTarget(rs[index], rs[name], op)
			if err != nil {
				return err
			}
			out, notices, err = e.ChaosExplorePVP(rs[world], rs[index], rs[name], rs[target], op, 818, 1, 0, func() int64 {
				if op == "executeEvent" {
					return 1
				}
				return 0
			}())
			if err != nil {
				return err
			}
			if err = e.ChaosJourneyProjectPresence(rs[index], rs[name], out); err != nil {
				return err
			}
			if abort {
				return errors.New("injected pvp rollback")
			}
			return nil
		})
		return out, notices, err
	}
	for _, n := range names {
		_, _, err := call(a, n, "enter", false)
		must(err)
	}
	state := func(store *storage.Store, n string) (*storage.Role, *ChaosJourneyExploreState) {
		t.Helper()
		r, err := store.LoadOrCreate(n, inits[n])
		must(err)
		s, err := readPrivate[*ChaosJourneyExploreState](r, chaosJourneyStateKey)
		must(err)
		return r, s
	}
	for i := 0; i < 3; i++ {
		_, _, err := call(a, names[0], "explore", false)
		must(err)
		for j := 0; j < 3; j++ {
			_, s := state(a, names[0])
			if s.Event == nil {
				break
			}
			now++
			_, _, err = call(a, names[0], "executeEvent", false)
			must(err)
		}
	}
	_, _, err := call(a, names[0], "explore", false)
	must(err)
	r, sa := state(a, names[0])
	victim, sb := state(a, names[1])
	jade := Get(r, Key(13005, 101000))
	score := sa.Score
	hp := sb.HP
	if sa.Event == nil || sa.Event.TargetPlayerID != victim.ID || sa.PVPAccount != names[1] {
		t.Fatalf("real encounter absent: %+v", sa.Event)
	}
	if _, _, err = call(a, names[0], "executeEvent", true); err == nil {
		t.Fatal("missing rollback")
	}
	_, after := state(b, names[1])
	if after.HP != hp || after.HitSeq != 0 {
		t.Fatal("rollback leaked victim")
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	var mu sync.Mutex
	var pushes []ChaosJourneyPVPNotice
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			out, n, err := call(s, names[0], "executeEvent", false)
			if err == nil {
				won.Add(1)
				mu.Lock()
				pushes = n
				mu.Unlock()
				if out.(map[string]any)["win"] != true {
					t.Errorf("expected strong real formation kill: %+v", out)
				}
			} else if !IsRefusal(err) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("duplicate attack success %d", won.Load())
	}
	r, sa = state(a, names[0])
	victim, sb = state(a, names[1])
	if Get(r, Key(13005, 101000)) != jade+1 || sa.Score != score+1 || sa.Kills != 1 || sa.Streak != 1 || sb.HP != 0 || sb.Deaths != 1 || sb.Life != 2 || len(sa.Battles) != 1 {
		t.Fatalf("bad committed combat: a=%+v b=%+v", sa, sb)
	}
	if len(pushes) != 4 {
		t.Fatalf("expected victim + three regional marquees, got %d", len(pushes))
	}
	w, err := a.LoadOrCreate(world, inits[world])
	must(err)
	var hit *ChaosJourneyPVPPush
	for _, n := range pushes {
		current, _ := state(a, n.Account)
		code, data, err := n.Push.Refresh(w, current)
		must(err)
		if code != n.Push.Kind || data == nil {
			t.Fatalf("valid push dropped %d", n.Push.Kind)
		}
		if code == 2700070 {
			hit = n.Push
		}
	}
	if hit == nil {
		t.Fatal("missing hit")
	}
	oldHP := sb.HP
	_, _, err = call(a, names[1], "leave", false)
	must(err)
	current, _ := state(a, names[1])
	code, _, err := hit.Refresh(w, current)
	must(err)
	if code != 0 {
		t.Fatal("left victim stale push")
	}
	_, _, err = call(a, names[1], "enter", false)
	must(err)
	current, _ = state(a, names[1])
	code, _, err = hit.Refresh(w, current)
	must(err)
	if code != 0 {
		t.Fatal("reentered victim stale hit")
	}
	if oldHP != 0 {
		t.Fatal("expected killed fixture")
	}
	c := open()
	defer c.Close()
	_, saved := state(c, names[0])
	if saved.Kills != 1 || saved.Score != score+1 || saved.Event != nil {
		t.Fatal("reopen lost combat")
	}
	now += 60
	_, _, err = call(a, names[1], "enter", false)
	must(err)
	current, recovered := state(a, names[1])
	if recovered.HP != recovered.MaxHP {
		t.Fatal("timed recovery missing")
	}
	code, _, err = hit.Refresh(w, current)
	must(err)
	if code != 0 {
		t.Fatal("death replay after recovery")
	}
	for _, n := range pushes {
		if n.Push.Kind == 2700071 {
			current, _ := state(a, n.Account)
			current.Set(1061, 2)
			code, _, err = n.Push.Refresh(w, current)
			must(err)
			if code != 0 {
				t.Fatal("cross-server notice")
			}
		}
	}
	now += 7 * 86400
	current, _ = state(a, names[1])
	code, _, err = hit.Refresh(w, current)
	must(err)
	if code != 0 {
		t.Fatal("cross-period hit")
	}
}

func TestChaosJourneyPVPNonlethalAndStaleTarget(t *testing.T) {
	e := teamPveTestEngine(t)
	period, _, _ := e.activityPeriod()
	now := period + 2*86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	w := &storage.Role{ID: 9000000000611, Account: "pvp-world", Attributes: map[string]any{}}
	index := &storage.Role{ID: 9000000000818, Account: "pvp-presence", Attributes: map[string]any{}}
	a, b := teamPveTestRole(t, e, 11, "weak"), teamPveTestRole(t, e, 22, "strong")
	b.Set(Key(2022, 102001), 300)
	for _, r := range []*storage.Role{a, b} {
		r.Set(Key(2004, 8022), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(13005, 176052), 100)
		if err := e.Sync(r); err != nil {
			t.Fatal(err)
		}
		v, _, err := e.ChaosExplorePVP(w, index, r, nil, "enter", 818, 0, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err = e.ChaosJourneyProjectPresence(index, r, v); err != nil {
			t.Fatal(err)
		}
	}
	sa, _ := readPrivate[*ChaosJourneyExploreState](a, chaosJourneyStateKey)
	sa.Serial = 3
	if err := writePrivate(a, chaosJourneyStateKey, sa); err != nil {
		t.Fatal(err)
	}
	energy := Get(a, Key(13005, 176052))
	jade := Get(a, Key(13005, 101000))
	_, _, err := e.ChaosExplorePVP(w, index, a, b, "explore", 818, 1, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if Get(a, Key(13005, 176052)) != energy-1 {
		t.Fatal("discovery did not debit")
	}
	_, before := func() (*storage.Role, *ChaosJourneyExploreState) {
		s, _ := readPrivate[*ChaosJourneyExploreState](b, chaosJourneyStateKey)
		return b, s
	}()
	out, notices, err := e.ChaosExplorePVP(w, index, a, b, "executeEvent", 818, 0, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := readPrivate[*ChaosJourneyExploreState](b, chaosJourneyStateKey)
	if out.(map[string]any)["win"] != false || sb.HP >= before.HP || sb.HP <= 0 || len(notices) != 1 || notices[0].Push.Kind != 2700070 || Get(a, Key(13005, 101000)) != jade {
		t.Fatal("nonlethal invented award or marquee", out, len(notices))
	}
	_, _, err = e.ChaosExplorePVP(w, index, b, nil, "enter", 818, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	same, _ := readPrivate[*ChaosJourneyExploreState](b, chaosJourneyStateKey)
	if same.HP != sb.HP {
		t.Fatal("reenter healed nonlethal injury")
	}
	if _, _, err = e.ChaosExplorePVP(w, index, a, b, "executeEvent", 818, 0, 0, 1); !IsRefusal(err) {
		t.Fatal("repeated event accepted", err)
	}
	sa, _ = readPrivate[*ChaosJourneyExploreState](a, chaosJourneyStateKey)
	sa.Serial = 7
	_ = writePrivate(a, chaosJourneyStateKey, sa)
	_, _, err = e.ChaosExplorePVP(w, index, a, b, "explore", 818, 1, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = e.ChaosExplorePVP(w, index, b, nil, "leave", 818, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, n, err := e.ChaosExplorePVP(w, index, a, b, "executeEvent", 818, 0, 0, 1); !IsRefusal(err) || len(n) != 0 {
		t.Fatal("departed target accepted", err)
	}
	if _, err = e.ChaosHelp(w, a, nil, "eventAction", 818, 2, 0); err != nil {
		t.Fatal("stale PVP skip unavailable", err)
	}
	sa, _ = readPrivate[*ChaosJourneyExploreState](a, chaosJourneyStateKey)
	if sa.Event != nil || sa.PVPAccount != "" {
		t.Fatal("skip retained encounter")
	}
}
