package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestFourSeaLocalPVPNotificationsAtomic(t *testing.T) {
	e := teamPveTestEngine(t)
	begin, _, _ := e.activityPeriod()
	now := begin + 86400
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	open := func() *storage.Store {
		var st *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
			st, err = storage.OpenConfig(cfg)
		} else {
			st, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := open()
	defer func() { st.Close() }()
	prefix := fmt.Sprintf("four-sea-push-%d", time.Now().UnixNano())
	world, boats := prefix+"-world", prefix+"-boats"
	names := []string{prefix + "-a", prefix + "-v", prefix + "-o", prefix + "-foreign"}
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role { return &storage.Role{ID: 900866, Account: world, Attributes: map[string]any{}} }, boats: func() *storage.Role { return &storage.Role{ID: 900867, Account: boats, Attributes: map[string]any{}} }}
	for i, name := range names {
		makers[name] = func() *storage.Role {
			r := &storage.Role{ID: base + int64(i), Account: name, Attributes: map[string]any{"7001": fmt.Sprintf("航海%d", i)}}
			r.Set(1061, 1)
			if i == 3 {
				r.Set(1061, 2)
			}
			r.Set(Key(2004, 2066), 1)
			r.Set(62099, 600)
			r.Set(Key(13005, 125007), 10)
			return r
		}
	}
	call := func(store *storage.Store, name, op string, args gameconfig.Row, abort bool) (any, []FourSeaLocalNotice, error) {
		var out any
		var ns []FourSeaLocalNotice
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = int64(866)
		_, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, ns, er = e.LocalFourSeaWithNotices(rs[world], rs[boats], rs[name], rs, op, args)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
		if err != nil {
			ns = nil
		}
		return out, ns, err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func(a string) *storage.Role { r, err := st.LoadOrCreate(a, makers[a]); must(err); return r }
	state := func(a string) *fourSeaLocalUser {
		p, err := readPrivate[*fourSeaLocalUser](load(a), "fourSea:local:866")
		must(err)
		return p
	}
	for _, name := range names {
		_, _, err := call(st, name, "enterAct", nil, false)
		must(err)
	}
	var final []FourSeaLocalNotice
	for kill := 0; kill < 5; kill++ {
		if kill > 0 {
			now += 61
			_, _, err := call(st, names[1], "enterAct", nil, false)
			must(err)
		}
		for attempt := 0; attempt < 4; attempt++ {
			_, _, err := call(st, names[0], "explore", gameconfig.Row{"useCnt": int64(0)}, false)
			must(err)
			if state(names[0]).Event.TargetID > 0 {
				break
			}
			_, _, err = call(st, names[0], "playerActionExplore", gameconfig.Row{"action": int64(2)}, false)
			must(err)
		}
		ev := state(names[0]).Event
		if ev == nil || ev.TargetID != base+1 {
			t.Fatal("missing real target", ev)
		}
		if kill == 0 {
			st.Close()
			st = open()
			if state(names[0]).Event.TargetID != base+1 {
				t.Fatal("encounter not durable")
			}
			_, n, err := call(st, names[0], "executeExplore", nil, true)
			if err == nil || len(n) != 0 || state(names[1]).Blood != 1000 {
				t.Fatal("rollback changed target")
			}
		}
		_, partial, err := call(st, names[0], "executeExplore", nil, false)
		must(err)
		if state(names[1]).Blood != 400 {
			t.Fatal("nonfatal HP not real")
		}
		for _, n := range partial {
			if n.Opcode == 1350042 || n.Opcode == 1350043 {
				t.Fatal("nonfatal hit announced kill")
			}
		}
		if _, n, err := call(st, names[0], "executeExplore", nil, false); !IsRefusal(err) || len(n) > 0 {
			t.Fatal("cooldown did not refuse")
		}
		now += 61
		other := open()
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		all := make(chan []FourSeaLocalNotice, 2)
		for _, store := range []*storage.Store{st, other} {
			wg.Add(1)
			go func(store *storage.Store) {
				defer wg.Done()
				_, n, err := call(store, names[0], "executeExplore", nil, false)
				errs <- err
				all <- n
			}(store)
		}
		wg.Wait()
		other.Close()
		close(errs)
		close(all)
		successes := 0
		for err := range errs {
			if err == nil {
				successes++
			} else if !IsRefusal(err) {
				t.Fatal(err)
			}
		}
		if successes != 1 {
			t.Fatal("duplicate shot", successes)
		}
		final = nil
		for n := range all {
			final = append(final, n...)
		}
		if state(names[1]).Blood != 0 || state(names[0]).WinCount != int64(kill+1) {
			t.Fatal("combat not saved")
		}
		seenDeath := false
		for _, n := range final {
			if n.Opcode == 1350042 {
				seenDeath = true
				op, body, err := n.Data.RefreshForRole(e, load(world), load(n.Account))
				must(err)
				if op != 1350042 || body == nil {
					t.Fatal("death hidden")
				}
			}
		}
		if !seenDeath {
			t.Fatal("death notification missing")
		}
	}
	if Get(load(names[0]), Key(13005, 125007)) != 15 || Get(load(names[1]), Key(13005, 125007)) != 5 || Get(load(names[0]), Key(13005, 125011)) != 5 {
		t.Fatal("actual transfer/score mismatch")
	}
	seenMarquee := false
	var death *FourSeaLocalPush
	for _, n := range final {
		if n.Opcode == 1350043 {
			if n.Account == names[3] {
				t.Fatal("cross server notice")
			}
			if n.Account == names[2] {
				seenMarquee = true
				op, data, err := n.Data.RefreshForRole(e, load(world), load(n.Account))
				must(err)
				if op != 1350043 || data == nil {
					t.Fatal("marquee missing")
				}
			}
		}
		if n.Opcode == 1350042 {
			death = n.Data
		}
	}
	if !seenMarquee || death == nil {
		t.Fatal("fifth kill did not broadcast")
	}
	st.Close()
	st = open()
	if state(names[0]).WinCount != 5 || len(state(names[1]).Logs) != 10 {
		t.Fatal("combat history not durable")
	}
	now += 61
	_, _, err := call(st, names[1], "enterAct", nil, false)
	must(err)
	op, data, err := death.RefreshForRole(e, load(world), load(names[1]))
	must(err)
	if op != 0 || data != nil {
		t.Fatal("old death replayed after revival")
	}
	now += 8 * 86400
	op, data, err = final[0].Data.RefreshForRole(e, load(world), load(final[0].Account))
	must(err)
	if op != 0 || data != nil {
		t.Fatal("old period push")
	}
}
