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

func TestRocketMakeAtomicSharedAwards(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, er = storage.OpenConfig(p)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	prefix := fmt.Sprintf("rocket-make-%d", time.Now().UnixNano())
	owner, guest, world := prefix+"a", prefix+"b", prefix+"w"
	testServer := time.Now().UnixMicro()
	inits := map[string]func() *storage.Role{}
	for i, acc := range []string{owner, guest, world} {
		inits[acc] = func() *storage.Role {
			r := &storage.Role{Account: acc, ID: 918410 + int64(i), Attributes: map[string]any{}}
			r.Set(3001, 31)
			r.Set(1061, testServer)
			r.Set(7001, acc)
			r.Set(Key(2004, 8034), true)
			r.Set(Key(13005, 181002), 20)
			r.Set(Key(13005, 181003), 3)
			r.Set(Key(13005, 181015), 3)
			r.Set(Key(1022, 102001), true)
			r.Set(Key(1022, 102002), true)
			return r
		}
	}
	scope, err := e.RocketNoticeScope(inits[owner]())
	if err != nil {
		t.Fatal(err)
	}
	inits[scope] = func() *storage.Role { return ChatInitial(scope) }
	nonce := fmt.Sprintf("%016x%032x", now.Unix(), 841)
	seq := int64(1)
	actor, op := owner, "make"
	in := RocketMakeInput{Count: 1}
	run := func(st *storage.Store, fail bool) error {
		_, er := st.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			jobs, er := e.RocketFlightJobs(rs[world])
			if er != nil {
				return er
			}
			for _, job := range jobs {
				if _, er = e.AdvanceRocketFlight(rs[world], rs[job.OwnerAccount], rs[scope], job.ID); er != nil {
					return er
				}
			}
			_, er = e.LimitedReceipt(rs[actor], nonce, seq, "rocketMake."+op, in, func(c *storage.Role) (any, error) { return e.RocketMakeWithNotice(rs[world], c, rs[scope], op, in) })
			if er != nil {
				return er
			}
			for _, acc := range []string{owner, guest} {
				if er = e.RocketMakeRefresh(rs[world], rs[acc]); er != nil {
					return er
				}
			}
			if fail {
				return errors.New("injected commit failure")
			}
			return nil
		})
		return er
	}
	parallel := func() {
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				st := a
				if i%2 != 0 {
					st = b
				}
				errs <- run(st, false)
			}(i)
		}
		wg.Wait()
		close(errs)
		for er := range errs {
			if er != nil {
				t.Fatal(er)
			}
		}
	}
	// Independent calls share only SQL/Redis transactions in the real-store run.
	parallel()
	load := func(acc string) *storage.Role {
		r, er := a.LoadOrCreate(acc, inits[acc])
		if er != nil {
			t.Fatal(er)
		}
		return r
	}
	r := load(owner)
	if Get(r, Key(13005, 181002)) != 19 || Get(r, 2335) != 1 || Get(r, Key(13005, 181001)) != 1 {
		t.Fatal("manufacture replay double debit", r.Attributes)
	}
	if score, er := e.RocketMakeScore(r); er != nil || score != 1 {
		t.Fatal("qualification", score, er)
	}
	seq++
	op = "launch"
	in = RocketMakeInput{ItemID: 181003}
	parallel()
	w, _ := rocketWorld(load(world))
	if len(w.Launches) != 1 {
		t.Fatal("duplicate launch", len(w.Launches))
	}
	var id int64
	for k := range w.Launches {
		id = k
	}
	r = load(owner)
	if Get(r, 12335) != 1 || Get(r, Key(13005, 181003)) < 2 || Get(r, Key(13005, 181001)) != 6 {
		t.Fatal("launch accounting")
	}
	actor = guest
	seq++
	op = "board"
	in = RocketMakeInput{LaunchID: id, SeatIndex: 0, GiantID: 102001, SpacesuitID: 181015}
	parallel()
	g := load(guest)
	if Get(g, Key(13005, 181015)) != 2 || Get(g, Key(13005, 181001)) != 2 {
		t.Fatal("board accounting")
	}
	w, _ = rocketWorld(load(world))
	if w.Launches[id].End != now.Unix()+360 {
		t.Fatal("full rocket preparation")
	}
	refs, _ := e.rocketMakeState(load(owner))
	if refs.Refs[id].End != now.Unix()+360 {
		t.Fatal("owner timer not refreshed")
	}
	seq++
	op = "settle"
	in = RocketMakeInput{}
	if er := run(a, false); er != nil {
		t.Fatal(er)
	}
	if Get(load(guest), Key(13005, 182001)) != 0 {
		t.Fatal("early settle manufactured flight")
	}
	now = now.Add(360 * time.Second)
	seq++
	if er := run(a, true); er == nil {
		t.Fatal("missing injected failure")
	}
	if Get(load(guest), Key(13005, 182001)) != 0 {
		t.Fatal("rollback asset leak")
	}
	parallel()
	if Get(load(guest), Key(13005, 182001)) != 1 || Get(load(guest), 9335) != 0 {
		t.Fatal("guest settle replay")
	}
	actor = owner
	seq++
	parallel()
	if Get(load(owner), Key(13005, 182001)) != 1 {
		t.Fatal("owner settle replay")
	}
	score, _ := e.RocketMakeScore(load(owner))
	if score != 6 {
		t.Fatal("settle created honor", score)
	}
	seq++
	op = "board"
	in = RocketMakeInput{LaunchID: id, SeatIndex: 0, GiantID: 102002, SpacesuitID: 181015}
	if er := run(a, false); !IsRefusal(er) {
		t.Fatal("boarding departed flight", er)
	}
	// A private-copy failure rolls shared reservation and qualification back too.
	seq++
	op = "launch"
	in = RocketMakeInput{ItemID: 181003}
	before, _ := json.Marshal(load(world))
	if er := run(a, true); er == nil {
		t.Fatal("expected rollback")
	}
	after, _ := json.Marshal(load(world))
	if string(before) != string(after) {
		t.Fatal("failed transaction changed world")
	}
	// A flight spanning the stage boundary remains claimable without late honor.
	_, end, _, _ := e.RocketWindow()
	now = time.Unix(end-100, 0)
	seq++
	if er := run(a, false); er != nil {
		t.Fatal(er)
	}
	seq++
	op = "urgent"
	w, _ = rocketWorld(load(world))
	in = RocketMakeInput{LaunchID: w.Next}
	if er := run(a, false); er != nil {
		t.Fatal(er)
	}
	w, _ = rocketWorld(load(world))
	x := w.Launches[w.Next]
	if !x.Seats[0].NPC || x.Seats[0].PlayerID != 0 || x.End != now.Unix()+120 {
		t.Fatal("actual system urgent boarding")
	}
	score, _ = e.RocketMakeScore(load(owner))
	now = time.Unix(end+20, 0)
	seq++
	op = "make"
	in = RocketMakeInput{Count: 1}
	if er := run(a, false); !IsRefusal(er) {
		t.Fatal("closed make accepted", er)
	}
	seq++
	op = "settle"
	in = RocketMakeInput{}
	if er := run(a, false); er != nil {
		t.Fatal(er)
	}
	if n, _ := e.RocketMakeScore(load(owner)); n != score {
		t.Fatal("late qualification changed")
	}
	rows, _, err := ChatRead(load(scope), 0)
	if err != nil || len(rows) != 6 {
		t.Fatal("atomic launch/takeoff notices", rows, err)
	}
	for _, row := range rows {
		if row.ContentType != 28 || row.RoomID != "1005-841" {
			t.Fatal("native notice", row)
		}
	}
	// Reopen the store and roll one complete week; inventory and records survive.
	c := open()
	defer c.Close()
	room, er := c.LoadOrCreate(scope, inits[scope])
	if er != nil {
		t.Fatal(er)
	}
	rows, _, er = ChatRead(room, 0)
	if er != nil || len(rows) != 6 {
		t.Fatal("reopen lost notices", rows, er)
	}
	oldScope := scope
	now = now.Add(7 * 24 * time.Hour)
	scope, err = e.RocketNoticeScope(load(owner))
	if err != nil || scope == oldScope {
		t.Fatal("notice period isolation", scope, err)
	}
	delete(inits, oldScope)
	inits[scope] = func() *storage.Role { return ChatInitial(scope) }
	nonce = fmt.Sprintf("%016x%032x", now.Unix(), 842)
	seq++
	op = "enter"
	if er := run(c, false); er != nil {
		t.Fatal(er)
	}
	s, _ := e.rocketMakeState(load(owner))
	if s.Count != 0 || s.Score != 0 || len(s.Records) != 2 || Get(load(owner), Key(13005, 182001)) != 2 {
		t.Fatal("week rollover", s)
	}
}

func TestRocketMakeMultiSeatAndNaturalGuide(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "owner", Attributes: map[string]any{}}
	world := &storage.Role{Attributes: map[string]any{}}
	r.Set(5001, 29)
	if err = e.Sync(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2004, 8034)) == 0 {
		t.Fatal("natural unlock")
	}
	r.Set(Key(13005, 181005), 1)
	r.Set(Key(13005, 181015), 2)
	for _, g := range []int64{102001, 102002} {
		r.Set(Key(1022, g), true)
	}
	if _, err = e.RocketMake(world, r, "launch", RocketMakeInput{ItemID: 181005}); err != nil {
		t.Fatal(err)
	}
	for i, g := range []int64{102001, 102002} {
		if _, err = e.RocketMake(world, r, "board", RocketMakeInput{LaunchID: 1, SeatIndex: int64(i), GiantID: g, SpacesuitID: 181015}); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := e.rocketMakeState(r)
	if len(rocketMakeGiantIDs(s)) != 2 {
		t.Fatal("multi giant reservation")
	}
	if _, err = e.RocketMake(world, r, "board", RocketMakeInput{LaunchID: 1, SeatIndex: 2, GiantID: 102001, SpacesuitID: 181015}); !IsRefusal(err) {
		t.Fatal("giant double reservation")
	}
	now = now.Add(3660 * time.Second)
	result, err := e.RocketMake(world, r, "settle", RocketMakeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 182001)) != 3 || len(result.(map[string]any)["list"].([]any)) != 1 {
		t.Fatal("owner plus two passengers")
	}
	settled := result.(map[string]any)["list"].([]any)[0].(map[string]any)
	if len(settled["seats"].([]rocketMakeSeat)) != 2 || settled["memberCount"] != 2 {
		t.Fatal("result displayed vacant seats as passengers", settled)
	}
	actualWorld, er := rocketWorld(world)
	if er != nil || len(actualWorld.Launches[1].Seats) != 5 {
		t.Fatal("result filtering changed live seat capacity", er)
	}
	if path := os.Getenv("ROCKET_RESULT_WIRE_OUT"); path != "" {
		b, er := json.Marshal(settled)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(path, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
	for _, gid := range []int64{7291, 7292, 7293, 7294, 7295} {
		row := cfg.Get("Guide", gid)
		for _, con := range row.A("unlock_con") {
			if ok, er := e.Check(r, con, 0); er != nil || !ok {
				t.Fatal("guide", gid, ok, er)
			}
		}
	}
	// Priority checks use the configured suit quality; no early flight or invented giant.
	r.Set(Key(13005, 181003), 8)
	r.Set(Key(13005, 181015), 1)
	if _, err = e.RocketMake(world, r, "setting", RocketMakeInput{Qualities: []int64{6}}); err != nil {
		t.Fatal(err)
	}
	launch, err := e.RocketMake(world, r, "launch", RocketMakeInput{ItemID: 181003})
	if err != nil {
		t.Fatal(err)
	}
	id := launch.(map[string]any)["rocket"].(map[string]any)["launchId"].(int64)
	board := RocketMakeInput{LaunchID: id, SeatIndex: 0, GiantID: 102001, SpacesuitID: 181015}
	if _, err = e.RocketMake(world, r, "board", board); !IsRefusal(err) {
		t.Fatal("priority accepted low quality", err)
	}
	now = now.Add(600 * time.Second)
	if _, err = e.RocketMake(world, r, "board", board); err != nil {
		t.Fatal("expired priority did not open", err)
	}
	// Keep real completed flights unclaimed across a week. Counts roll, claims do not vanish.
	r.Set(3335, 17)
	now = now.Add(7 * 24 * time.Hour)
	if err = e.RocketMakeProject(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, 2335) != 0 || Get(r, 12335) != 0 || Get(r, 3335) != 0 {
		t.Fatal("weekly authoritative counters")
	}
	if _, err = e.RocketMake(world, r, "settle", RocketMakeInput{}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 182001)) != 5 {
		t.Fatal("old actual claims lost")
	}
	// Five-flight receipt batches stay bounded and eventually drain all actual claims.
	for batch := 0; batch < 2; batch++ {
		for i := 0; i < 3; i++ {
			if _, err = e.RocketMake(world, r, "launch", RocketMakeInput{ItemID: 181003}); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(3660 * time.Second)
	}
	v, err := e.RocketMake(world, r, "settle", RocketMakeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.(map[string]any)["list"].([]any)) != 5 || Get(r, 9335) != 1 {
		t.Fatal("bounded first settlement")
	}
	v, err = e.RocketMake(world, r, "settle", RocketMakeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.(map[string]any)["list"].([]any)) != 1 || Get(r, 9335) != 0 {
		t.Fatal("settlement drain")
	}
}
