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

func TestTeamPveNextSweepRealLayers(t *testing.T) {
	e := teamPveTestEngine(t)
	r := teamPveTestRole(t, e, 8001, "sweep-isolated")
	w := &storage.Role{ID: 9000000000301, Account: "sweep-world", Attributes: map[string]any{}}
	rs := map[string]*storage.Role{r.Account: r, w.Account: w}
	call := func(op string, args gameconfig.Row) any {
		t.Helper()
		out, err := e.TeamPveLobbyCommand(w, r, rs, op, args)
		if err != nil {
			t.Fatal(op, err)
		}
		return out
	}
	r.Set(6301, 21)
	call("teamCreate", gameconfig.Row{"teamName": "真实扫荡"})
	f := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
	f.Giants[0] = TeamPveGiant{PlayerID: r.ID, Tid: 102001}
	call("embattle", gameconfig.Row{"formation": f})
	call("teamLock", nil)
	attempts := Get(r, 4301)
	out := call("sweep", nil).(map[string]any)["team"].(*TeamPveTeam)
	if out.Storey != 11 || Get(r, 4301) != attempts || Get(r, 6301) != 21 {
		t.Fatal("sweep invented progression", out.Storey)
	}
	if _, err := e.TeamPveLobbyCommand(w, r, rs, "sweep", nil); !IsRefusal(err) {
		t.Fatal("repeat sweep", err)
	}
	l, err := e.teamPveRead(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Scores) != 0 {
		t.Fatal("sweep invented ranking")
	}
	reports, err := readPrivate[[]teamPveReport](r, "teamPve:reports")
	if err != nil || len(reports) != 0 {
		t.Fatal("sweep invented report")
	}
}

func TestTeamPveNextRankFrozenBestIdentityAndClaim(t *testing.T) {
	e := teamPveTestEngine(t)
	r := teamPveTestRole(t, e, 8002, "rank-isolated")
	w := &storage.Role{Account: "rank-world", Attributes: map[string]any{}}
	week, _ := e.teamPveWeek()
	l := teamPveLobby{Week: week}
	team := &teamPveRecord{Team: TeamPveTeam{TeamID: 1, Captain: r.ID, Difficulty: Get(r, 3301), ServerID: Get(r, 1061), Storey: 20, Teammate: []TeamPveMember{{PlayerID: r.ID}}}, Accounts: map[int64]string{r.ID: r.Account}}
	e.teamPveRecordScore(&l, team)
	team.Team.TeamID = 2
	team.Team.Storey = 30
	e.teamPveRecordScore(&l, team)
	if err := writePrivate(w, TeamPveLobbyKey, l); err != nil {
		t.Fatal(err)
	}
	query := func() map[string]any {
		t.Helper()
		o, err := e.TeamPveNextCommand(w, r, "rank", 100)
		if err != nil {
			t.Fatal(err)
		}
		return o.(map[string]any)
	}
	if q := query(); q["myRank"] != int64(1) || q["myValue"] != int64(30) {
		t.Fatal(q)
	}
	if _, err := e.TeamPveNextCommand(w, r, "gainRankAward", 100); !IsRefusal(err) {
		t.Fatal("early claim", err)
	}
	e.Now = func() time.Time { return time.Unix(week+167*3600, 0) }
	query()
	l, _ = e.teamPveRead(w)
	team.Team.Storey = 99
	e.teamPveRecordScore(&l, team)
	if err := writePrivate(w, TeamPveLobbyKey, l); err != nil {
		t.Fatal(err)
	}
	if query()["myValue"] != int64(30) {
		t.Fatal("frozen ranking changed")
	}
	fixed, err := e.teamPvePermanentReward(r)
	if err != nil {
		t.Fatal(err)
	}
	before := Get(r, Key(13005, fixed.ID))
	if _, err = e.TeamPveNextCommand(w, r, "gainRankAward", 100); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, fixed.ID)) != before+fixed.Count {
		t.Fatal("award quantity")
	}
	r.Set(13301, 0)
	if _, err = e.TeamPveNextCommand(w, r, "gainRankAward", 100); !IsRefusal(err) {
		t.Fatal("receipt bypass", err)
	}
	r.Account = "reused-id"
	if query()["myRank"] != int64(0) {
		t.Fatal("identity reuse inherited rank")
	}
}

// Unique accounts and world only. No module adapter, chat or global business key.
func TestTeamPveNextRankConcurrentRollbackReopen(t *testing.T) {
	e := teamPveTestEngine(t)
	nonce := time.Now().UnixNano()
	r := teamPveTestRole(t, e, nonce%1000000000+2000, fmt.Sprint("pve-next-", nonce))
	r.Set(1061, nonce%1000000000+2000)
	w := &storage.Role{ID: 9000000000301, Account: fmt.Sprint("\x00system/pve-next-", nonce), Attributes: map[string]any{}}
	week, _ := e.teamPveWeek()
	l := teamPveLobby{Week: week}
	e.teamPveRecordScore(&l, &teamPveRecord{Team: TeamPveTeam{TeamID: nonce%1000000000 + 2000, Captain: r.ID, Storey: 20, ServerID: Get(r, 1061), Difficulty: Get(r, 3301), Teammate: []TeamPveMember{{PlayerID: r.ID}}}, Accounts: map[int64]string{r.ID: r.Account}})
	if err := writePrivate(w, TeamPveLobbyKey, l); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Unix(week+167*3600, 0) }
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	inits := map[string]func() *storage.Role{r.Account: func() *storage.Role { return egyptAutoClone(r) }, w.Account: func() *storage.Role { return egyptAutoClone(w) }}
	run := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.TeamPveNextCommand(rs[w.Account], rs[r.Account], "gainRankAward", 100)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("injected next rollback")
			}
			return nil
		})
		return err
	}
	if err := run(a, true); err == nil || IsRefusal(err) {
		t.Fatal("rollback not reached", err)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 16)
	for i := 0; i < 16; i++ {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- run(s, false) }()
	}
	wg.Wait()
	close(ch)
	won := 0
	for err := range ch {
		if err == nil {
			won++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if won != 1 {
		t.Fatal("duplicate claims", won)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(r.Account, inits[r.Account])
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := e.teamPvePermanentReward(saved)
	if err != nil {
		t.Fatal(err)
	}
	if Get(saved, Key(13005, fixed.ID)) != Get(r, Key(13005, fixed.ID))+fixed.Count {
		t.Fatal("non-exact durable grant")
	}
	receipt, err := readPrivate[teamPveRankReceipt](saved, "teamPve:rankReceipt")
	if err != nil || receipt.Week != week || receipt.RoleID != r.ID {
		t.Fatal("receipt not durable", err)
	}
	world, err := c.LoadOrCreate(w.Account, inits[w.Account])
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := e.teamPveRead(world)
	if err != nil || len(frozen.Finals) != 1 {
		t.Fatal("freeze not durable", err)
	}
	if err := run(c, false); !IsRefusal(err) {
		t.Fatal("reopened duplicate", err)
	}
}
