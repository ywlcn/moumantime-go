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

func teamPveTestEngine(t *testing.T) *Engine {
	t.Helper()
	e := ployTestEngine(t)
	now := int64(1800000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	week, _ := e.teamPveWeek()
	now = week + 11*3600
	if len(e.Config.Tables["TeamPveDifficulty"]) == 0 {
		t.Fatal("team pve production config not loaded")
	}
	return e
}
func teamPveTestRole(t *testing.T, e *Engine, id int64, account string) *storage.Role {
	t.Helper()
	lv := int64(0)
	for _, row := range e.Config.Tables["Leader"] {
		if row.N("leader_age") == 601 {
			lv = row.N("tid")
			break
		}
	}
	if lv == 0 {
		t.Fatal("team pve leader boundary missing")
	}
	r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(5001, lv)
	r.Set(Key(2004, 6015), 1)
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(2022, 102001), 1)
	if err := e.Sync(r); err != nil {
		t.Fatal(err)
	}
	e.TeamPveDaily(r)
	return r
}
func TestTeamPveLobbyRealApplicationsMembershipCaptainAndRefusals(t *testing.T) {
	e := teamPveTestEngine(t)
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/team-pve-test", Attributes: map[string]any{}}
	a := teamPveTestRole(t, e, 11, "team-lobby-a")
	b := teamPveTestRole(t, e, 12, "team-lobby-b")
	c := teamPveTestRole(t, e, 13, "team-lobby-c")
	d := teamPveTestRole(t, e, 14, "team-lobby-d")
	roles := map[string]*storage.Role{a.Account: a, b.Account: b, c.Account: c, d.Account: d, shared.Account: shared}
	call := func(r *storage.Role, op string, args gameconfig.Row, want bool) any {
		t.Helper()
		out, err := e.TeamPveLobbyCommand(shared, r, roles, op, args)
		if (err == nil) != want {
			t.Fatalf("%s %v %+v", op, err, out)
		}
		if err != nil && !IsRefusal(err) {
			t.Fatal(err)
		}
		return out
	}
	call(a, "difficultyConfig", nil, true)
	call(a, "difficulty", nil, true)
	created := call(a, "teamCreate", gameconfig.Row{"teamName": "真实三人队"}, true).(map[string]any)["team"].(*TeamPveTeam)
	id := created.TeamID
	if len(created.Teammate) != 1 || created.Captain != a.ID || created.Teammate[0].FightTeam.GiantList[0].PlayerID != a.ID || created.Teammate[0].FightTeam.GiantList[0].Atk <= 0 {
		t.Fatal("fake/missing player formation", created)
	}
	call(a, "teamCreate", gameconfig.Row{"teamName": "重复队"}, false)
	call(b, "teamJoin", gameconfig.Row{"teamId": id}, true)
	if Get(b, 24301) != 0 {
		t.Fatal("application became immediate membership")
	}
	list := call(a, "teamApplyList", nil, true).(map[string]any)["appliedList"].([]TeamPveApplication)
	if len(list) != 1 || list[0].PlayerID != b.ID || list[0].AppliedTime != e.Sec()*1000 {
		t.Fatal(list)
	}
	queried := call(b, "teamQuery", gameconfig.Row{"teamId": id}, true).(map[string]any)["team"].(*TeamPveTeam)
	if !queried.HasApplied {
		t.Fatal("applicant state missing")
	}
	call(b, "teamApplyPermit", gameconfig.Row{"playerId": b.ID}, false)
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": b.ID}, true)
	if Get(b, 1301) != id || Get(b, 24301) != 1 {
		t.Fatal("peer membership not atomically projected")
	}
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": b.ID}, false)
	call(c, "teamJoin", gameconfig.Row{"teamId": id}, true)
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": c.ID}, true)
	call(d, "teamJoin", gameconfig.Row{"teamId": id}, false)
	call(a, "teamDissolve", nil, false)
	call(b, "teamReady", nil, true)
	call(b, "teamUnready", nil, true)
	call(b, "teamAutoReady", nil, true)
	call(a, "teamTransfer", gameconfig.Row{"playerId": b.ID}, true)
	if Get(a, 22301) != 0 || Get(b, 22301) != 1 {
		t.Fatal("captain projection stale")
	}
	call(a, "teamKick", gameconfig.Row{"playerId": c.ID}, false)
	call(b, "teamKick", gameconfig.Row{"playerId": c.ID}, true)
	if Get(c, 1301) != 0 || Get(c, 24301) != 0 {
		t.Fatal("kicked player still joined")
	}
	call(a, "teamLeave", nil, true)
	call(b, "teamDissolve", nil, true)
	mine := call(b, "teamMy", nil, true).(map[string]any)["team"].(*TeamPveTeam)
	if mine != nil {
		t.Fatal("dissolved team survived")
	}
	before, _ := json.Marshal(shared)
	call(c, "teamQuery", gameconfig.Row{"teamId": id}, false)
	after, _ := json.Marshal(shared)
	if string(before) != string(after) {
		t.Fatal("invalid query changed ledger")
	}
}

func TestTeamPveLobbyConcurrentTwoCaptainsOneApplicantRollbackReopen(t *testing.T) {
	e := teamPveTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	aStore := open()
	defer aStore.Close()
	bStore := aStore
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		bStore = open()
		defer bStore.Close()
	}
	nonce := time.Now().UnixNano()
	accounts := []string{fmt.Sprintf("team-pve-%d-a", nonce), fmt.Sprintf("team-pve-%d-b", nonce), fmt.Sprintf("team-pve-%d-c", nonce), fmt.Sprintf("\x00system/team-pve-%d", nonce)}
	inits := map[string]func() *storage.Role{}
	for i, account := range accounts {
		i, account := i, account
		inits[account] = func() *storage.Role {
			if i == 3 {
				return &storage.Role{ID: 9000000000301, Account: account, Attributes: map[string]any{}}
			}
			return teamPveTestRole(t, e, nonce%1000000000+int64(i)+1000, account)
		}
	}
	world := accounts[3]
	var ids [2]int64
	for i := 0; i < 2; i++ {
		_, err := aStore.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			out, err := e.TeamPveLobbyCommand(rs[world], rs[accounts[i]], rs, "teamCreate", gameconfig.Row{"teamName": fmt.Sprintf("队伍%d", i)})
			if err == nil {
				ids[i] = out.(map[string]any)["team"].(*TeamPveTeam).TeamID
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range ids {
		_, err := aStore.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.TeamPveLobbyCommand(rs[world], rs[accounts[2]], rs, "teamJoin", gameconfig.Row{"teamId": id})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	applicant, err := aStore.LoadOrCreate(accounts[2], inits[accounts[2]])
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := aStore
			if i == 1 {
				store = bStore
			}
			_, err := store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
				_, err := e.TeamPveLobbyCommand(rs[world], rs[accounts[i]], rs, "teamApplyPermit", gameconfig.Row{"playerId": applicant.ID})
				return err
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("one player joined two teams", success)
	}
	committed, err := aStore.LoadOrCreate(world, inits[world])
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(committed)
	sentinel := errors.New("injected team pve rollback")
	_, err = aStore.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		_, err := e.TeamPveLobbyCommand(rs[world], rs[accounts[2]], rs, "teamLeave", nil)
		if err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	got, err := reopened.LoadOrCreate(world, inits[world])
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(got)
	if string(before) != string(after) {
		t.Fatal("team pve rollback/reopen changed ledger")
	}
	gotApplicant, err := reopened.LoadOrCreate(accounts[2], inits[accounts[2]])
	if err != nil || Get(gotApplicant, 24301) != 1 {
		t.Fatal("member projection lost after rollback/reopen", err)
	}
}

func TestTeamPveLobbyScopeFrozenDifficultyStageAndWeekRollover(t *testing.T) {
	e := teamPveTestEngine(t)
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/team-pve-boundary", Attributes: map[string]any{}}
	a := teamPveTestRole(t, e, 21, "team-boundary-a")
	b := teamPveTestRole(t, e, 22, "team-boundary-b")
	roles := map[string]*storage.Role{a.Account: a, b.Account: b, shared.Account: shared}
	created, err := e.TeamPveLobbyCommand(shared, a, roles, "teamCreate", gameconfig.Row{"teamName": "周周期测试"})
	if err != nil {
		t.Fatal(err)
	}
	teamID := created.(map[string]any)["team"].(*TeamPveTeam).TeamID
	b.Set(1061, 2)
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "teamJoin", gameconfig.Row{"teamId": teamID}); err == nil {
		t.Fatal("cross-server member admitted")
	}
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "teamQuery", gameconfig.Row{"teamId": teamID}); err == nil {
		t.Fatal("cross-server team exposed")
	}
	b.Set(1061, 1)
	b.Set(3301, 2)
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "teamJoin", gameconfig.Row{"teamId": teamID}); err == nil {
		t.Fatal("cross-difficulty member admitted")
	}
	first := Get(a, 3301)
	for _, row := range e.Config.Tables["Leader"] {
		if row.N("leader_age") == 701 {
			a.Set(5001, row.N("tid"))
			break
		}
	}
	e.TeamPveDaily(a)
	if Get(a, 3301) != first {
		t.Fatal("midweek leveling changed frozen group")
	}
	week, _ := e.teamPveWeek()
	e.Now = func() time.Time { return time.Unix(week+167*3600, 0) }
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamReady", nil); err == nil {
		t.Fatal("ready accepted after challenge phase")
	}
	e.Now = func() time.Time { return time.Unix(week+7*86400+11*3600, 0) }
	out, err := e.TeamPveLobbyCommand(shared, a, roles, "teamMy", nil)
	if err != nil || out.(map[string]any)["team"].(*TeamPveTeam) != nil || Get(a, 1301) != 0 || Get(a, 3301) <= first || Get(a, 24301) != 0 {
		t.Fatal("week rollover preserved old team or missed regrouping", out, err)
	}
}
