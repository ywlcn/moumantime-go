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

func westLandTeamTestRules(t *testing.T, e *Engine) TeamWestLandTeamRules {
	t.Helper()
	// Explicit fixture parameters, NOT recovered production activity configuration.
	r, err := TeamWestLandParseTeamRules(e.Sec()-10, e.Sec()+86400, map[string]string{"TEAM_WEST_LAND_NAME_LENGTH_LIMIT": "8", "TEAM_WEST_LAND_CREATE_NEED_INGOTS": "100001=6", "TEAM_WEST_LAND_APPLY_MAX_LIMIT": "10", "TEAM_WEST_LAND_USER_APPLY_MAX_LIMIT": "2", "TEAM_WEST_LAND_JOIN_CD": "60", "TEAM_WEST_LAND_TEAM_LIST_PAGE_SIZE": "10"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTeamWestLandTeamLifecycleAndConsumer(t *testing.T) {
	e := teamPveTestEngine(t)
	rules := westLandTeamTestRules(t, e)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := map[string]func() *storage.Role{"world": func() *storage.Role { return &storage.Role{ID: 999, Account: "world", Attributes: map[string]any{}} }}
	for _, id := range []int64{1, 2, 3} {
		id := id
		account := fmt.Sprint(id)
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 8030), 1)
			r.Set(7001, "真实成员"+account)
			r.Set(1061, 1)
			r.Set(1052, 7)
			r.Set(Key(13005, 100001), 20)
			return r
		}
	}
	call := func(account, op string, args gameconfig.Row) (any, error) {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = int64(867)
		var out any
		_, err := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.TeamWestLandTeamCommand(rs["world"], rs[account], rules, op, args)
			return er
		})
		return out, err
	}
	must := func(account, op string, args gameconfig.Row) any {
		t.Helper()
		out, err := call(account, op, args)
		if err != nil {
			t.Fatal(op, err)
		}
		return out
	}
	must("1", "enter", nil)
	created := must("1", "teamCreate", gameconfig.Row{"teamName": "西域使团"}).(map[string]any)
	number := created["teamData"].(map[string]any)["teamNo"].(int64)
	for _, id := range []string{"2", "3"} {
		must(id, "enter", nil)
		must(id, "teamApply", gameconfig.Row{"teamNo": number})
	}
	if _, err = call("2", "teamApplyVerify", gameconfig.Row{"teamNo": number, "userIds": []int64{3}, "approved": true}); !IsRefusal(err) {
		t.Fatal("nonleader approved", err)
	}
	if _, err = call("1", "teamApplyVerify", gameconfig.Row{"teamNo": number, "userIds": []int64{2, 3}, "approved": true}); !IsRefusal(err) {
		t.Fatal("overfull accepted", err)
	}
	must("1", "teamApplyVerify", gameconfig.Row{"teamNo": number, "userIds": []int64{2}, "approved": true})
	joined := must("2", "enter", nil)
	fixture, err := os.ReadFile("../../testdata/team-west-land-team.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected any
	if err = json.Unmarshal(fixture, &expected); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(expected)
	got, _ := json.Marshal(joined)
	if string(got) != string(want) {
		t.Fatalf("native team fixture drift: %s", got)
	}
	if file := os.Getenv("TEAM_WEST_LAND_FIXTURE_OUT"); file != "" {
		b, _ := json.MarshalIndent(joined, "", "  ")
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = call("3", "teamApply", gameconfig.Row{"teamNo": number}); !IsRefusal(err) {
		t.Fatal("full team accepted", err)
	}
	// A real committed score prohibits member removal. Test does not create rewards.
	_, err = s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		p, er := readPrivate[TeamWestLandExploreState](rs["world"], TeamWestLandWorldKey)
		if er != nil {
			return er
		}
		p.Users[2].Score = 1
		return writePrivate(rs["world"], TeamWestLandWorldKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"teamKickOut", "teamDissolve"} {
		if _, err = call("1", op, gameconfig.Row{"userId": int64(2)}); !IsRefusal(err) {
			t.Fatal("scored team changed", op, err)
		}
	}
	if _, err = call("2", "teamLeave", nil); !IsRefusal(err) {
		t.Fatal("scored member left", err)
	}
	_, err = s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		p, er := readPrivate[TeamWestLandExploreState](rs["world"], TeamWestLandWorldKey)
		if er != nil {
			return er
		}
		p.Users[2].Score = 0
		return writePrivate(rs["world"], TeamWestLandWorldKey, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	must("2", "teamLeave", nil)
	if _, err = call("2", "teamApply", gameconfig.Row{"teamNo": number}); !IsRefusal(err) {
		t.Fatal("join cooldown ignored", err)
	}
	must("1", "teamDissolve", nil)
	now := e.Sec() + 61
	e.Now = func() time.Time { return time.Unix(now, 0) }
	// Second creation deducts exactly the configured price, first was free.
	must("1", "teamCreate", gameconfig.Row{"teamName": "第二使团"})
	r, err := s.LoadOrCreate("1", initial["1"])
	if err != nil || Get(r, Key(13005, 100001)) != 14 {
		t.Fatal("creation price", err)
	}
	if _, err = call("1", "teamCreate", gameconfig.Row{"teamName": "重复"}); !IsRefusal(err) {
		t.Fatal("duplicate creation", err)
	}
	if _, err = TeamWestLandParseTeamRules(rules.Begin, rules.End, map[string]string{}); !IsRefusal(err) {
		t.Fatal("missing economics defaulted", err)
	}
	for _, name := range []string{"四个汉字😀😀😀", "\n不允许"} {
		if _, err = call("3", "teamCreate", gameconfig.Row{"teamName": name}); !IsRefusal(err) {
			t.Fatal("invalid UTF16/control name", err)
		}
	}
	bad := rules
	bad.NameLimit = 0
	_, err = s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
		_, er := e.TeamWestLandTeamCommand(rs["world"], rs["3"], bad, "teamCreate", gameconfig.Row{"activityId": int64(867), "teamName": "不发布"})
		return er
	})
	if !IsRefusal(err) {
		t.Fatal("missing rule accepted", err)
	}
}

func TestTeamWestLandTeamPeriodNeverReusesID(t *testing.T) {
	e := teamPveTestEngine(t)
	rules := westLandTeamTestRules(t, e)
	world := &storage.Role{ID: 999, Account: "world", Attributes: map[string]any{}}
	actor := &storage.Role{ID: 1, Account: "actor", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8030), 1)
	oldNext := rules.Begin*1000 + 100000
	if err := writePrivate(world, TeamWestLandWorldKey, TeamWestLandExploreState{Begin: rules.Begin - 1, NextTeam: oldNext}); err != nil {
		t.Fatal(err)
	}
	out, err := e.TeamWestLandTeamCommand(world, actor, rules, "teamCreate", gameconfig.Row{"activityId": int64(867), "teamName": "新期"})
	if err != nil {
		t.Fatal(err)
	}
	number := out.(map[string]any)["teamData"].(map[string]any)["teamNo"].(int64)
	if number != oldNext+1 {
		t.Fatal("period reused old team number", number)
	}
}

func TestTeamWestLandTeamMySQLConcurrentCreationRollback(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL config not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("read isolated config")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing non-isolated database")
	}
	e := teamPveTestEngine(t)
	rules := westLandTeamTestRules(t, e)
	prefix := fmt.Sprintf("stage2-c-west-%d", time.Now().UnixNano())
	owner, world := prefix+"/owner", prefix+"/world"
	initial := map[string]func() *storage.Role{owner: func() *storage.Role {
		r := &storage.Role{ID: 1, Account: owner, Attributes: map[string]any{}}
		r.Set(Key(2004, 8030), 1)
		r.Set(Key(13005, 100001), 20)
		return r
	}, world: func() *storage.Role {
		r := &storage.Role{ID: 999, Account: world, Attributes: map[string]any{}}
		p := TeamWestLandExploreState{Begin: rules.Begin, Users: map[int64]*TeamWestLandUser{1: {Account: owner, Created: 1}}, Teams: map[int64]*TeamWestLandExploreTeam{}}
		if er := writePrivate(r, TeamWestLandWorldKey, p); er != nil {
			panic(er)
		}
		return r
	}}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	call := func(store *storage.Store, rollback bool) error {
		_, er := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, er := e.TeamWestLandTeamCommand(rs[world], rs[owner], rules, "teamCreate", gameconfig.Row{"activityId": int64(867), "teamName": "真实事务"})
			if er == nil && rollback {
				return errors.New("injected rollback after debit")
			}
			return er
		})
		return er
	}
	if err = call(s, true); err == nil {
		t.Fatal("rollback not injected")
	}
	r, err := s2.LoadOrCreate(owner, initial[owner])
	if err != nil || Get(r, Key(13005, 100001)) != 20 {
		t.Fatal("rollback leaked debit", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 != 0 {
				store = s2
			}
			results <- call(store, false)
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
		t.Fatal("create count", success)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err = reopened.LoadOrCreate(owner, initial[owner])
	if err != nil || Get(r, Key(13005, 100001)) != 14 {
		t.Fatal("reopened debit", err)
	}
	w, err := reopened.LoadOrCreate(world, initial[world])
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[TeamWestLandExploreState](w, TeamWestLandWorldKey)
	if err != nil || len(p.Teams) != 1 || p.Users[1].Created != 2 || p.Users[1].Team == 0 {
		t.Fatal("reopened team", err)
	}
}
