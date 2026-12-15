package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func fourSeaTeamFixture(t *testing.T, prefix string) (*Engine, FourSeaTeamRules, map[string]func() *storage.Role) {
	e := teamPveTestEngine(t)
	rules := FourSeaTeamRules{Begin: e.Sec() - 100, TeamEnd: e.Sec() + 1000, End: e.Sec() + 2000, NameLimit: 12, CreateItem: 101000, CreateCount: 6, ApplyLimit: 10, UserApplyLimit: 3, JoinCD: 10, PageSize: 10, Servers: map[int64]bool{1: true, 2: true}}
	initial := map[string]func() *storage.Role{prefix + "/world": func() *storage.Role {
		return &storage.Role{ID: 900866, Account: prefix + "/world", Attributes: map[string]any{}}
	}}
	for id := int64(1); id <= 6; id++ {
		id := id
		account := fmt.Sprintf("%s/member-%d", prefix, id)
		initial[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 2066), 1)
			r.Set(1061, 1)
			if id == 6 {
				r.Set(1061, 2)
			}
			r.Set(62099, id*100)
			r.Set(24001, 999999)
			r.Set(Key(13005, 101000), 20)
			return r
		}
	}
	return e, rules, initial
}
func TestFourSeaTeamLifecycle(t *testing.T) {
	const prefix = "fourSea-team"
	e, rules, initial := fourSeaTeamFixture(t, prefix)
	st, _ := storage.New(t.TempDir())
	defer st.Close()
	call := func(id int64, op string, args gameconfig.Row) (any, []FourSeaTeamNotice, error) {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = int64(866)
		var data any
		var notices []FourSeaTeamNotice
		_, err := st.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var er error
			data, notices, er = e.FourSeaTeamCommand(rs[prefix+"/world"], rs[fmt.Sprintf("%s/member-%d", prefix, id)], rs, rules, op, args)
			return er
		})
		return data, notices, err
	}
	create := gameconfig.Row{"teamName": "航海队", "firstCreateFlg": false}
	out, _, err := call(1, "teamCreate", create)
	if err != nil {
		t.Fatal(err)
	}
	team := out.(map[string]any)["teamInfo"].(map[string]any)
	tid := team["teamId"].(int64)
	if team["fightValue"] != int64(100) {
		t.Fatal("used historic power", team)
	}
	fixture, err := os.ReadFile("../../testdata/four-sea-team.json")
	if err != nil {
		t.Fatal(err)
	}
	normalized := map[string]any{}
	raw, _ := json.Marshal(team)
	var expected any
	json.Unmarshal(fixture, &expected)
	json.Unmarshal(raw, &normalized)
	normalized["teamId"] = float64(1)
	if !reflect.DeepEqual(normalized, expected) {
		t.Fatal("native fixture mismatch", string(raw))
	}
	if _, _, err = call(6, "joinTeam", gameconfig.Row{"teamId": tid}); !IsRefusal(err) {
		t.Fatal("cross-server accepted", err)
	}
	for id := int64(2); id <= 5; id++ {
		if _, _, err = call(id, "joinTeam", gameconfig.Row{"teamId": tid}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err = call(2, "teamApplyAgree", gameconfig.Row{"playerId": int64(3)}); !IsRefusal(err) {
		t.Fatal("nonleader approval", err)
	}
	for id := int64(2); id <= 4; id++ {
		_, n, er := call(1, "teamApplyAgree", gameconfig.Row{"playerId": id})
		if er != nil || len(n) < 1 {
			t.Fatal("approval notification", er)
		}
	}
	if _, _, err = call(1, "teamApplyAgree", gameconfig.Row{"playerId": int64(5)}); !IsRefusal(err) {
		t.Fatal("fifth member accepted", err)
	}
	if _, _, err = call(1, "kickOutTeam", gameconfig.Row{"playerId": int64(2)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(2, "joinTeam", gameconfig.Row{"teamId": tid}); !IsRefusal(err) {
		t.Fatal("leave cooldown bypass", err)
	}
	if _, _, err = call(1, "teamApplyRefused", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err = call(1, "teamApplyAgree", gameconfig.Row{"playerId": int64(5)}); !IsRefusal(err) {
		t.Fatal("cleared applicant approved", err)
	}
	if _, _, err = call(1, "quitTeam", nil); err != nil {
		t.Fatal(err)
	}
	now := e.Sec()
	e.Now = func() time.Time { return time.Unix(now+11, 0) }
	if _, _, err = call(1, "teamCreate", gameconfig.Row{"teamName": "再航海", "firstCreateFlg": true}); err != nil {
		t.Fatal(err)
	}
	r, err := st.LoadOrCreate(prefix+"/member-1", initial[prefix+"/member-1"])
	if err != nil || Get(r, Key(13005, 101000)) != 14 || Get(r, 12125) != 1 || Get(r, 15125) == 0 {
		t.Fatal("create charge/projection", err)
	}
	e.Now = func() time.Time { return time.Unix(rules.TeamEnd, 0) }
	if _, _, err = call(1, "quitTeam", nil); !IsRefusal(err) {
		t.Fatal("group deadline ignored", err)
	}
	if _, _, err = call(6, "teamCreate", gameconfig.Row{"teamName": "晚到队", "firstCreateFlg": true}); err != nil {
		t.Fatal("late ungrouped creation refused", err)
	}
}

func TestFourSeaTeamMySQLConcurrentCreate(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL configuration not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated config")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing nonisolated database")
	}
	prefix := fmt.Sprintf("stage2-b-fourSea-team-%d", time.Now().UnixNano())
	e, rules, initial := fourSeaTeamFixture(t, prefix)
	rules.JoinCD = 0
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
	call := func(store *storage.Store, op string, fail bool) error {
		_, err := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			_, _, er := e.FourSeaTeamCommand(rs[prefix+"/world"], rs[prefix+"/member-1"], rs, rules, op, gameconfig.Row{"activityId": int64(866), "teamName": "并发队", "firstCreateFlg": true})
			if er == nil && fail {
				return Deny("injected post-deduction rollback")
			}
			return er
		})
		return err
	}
	if err = call(s, "teamCreate", false); err != nil {
		t.Fatal(err)
	}
	if err = call(s, "quitTeam", false); err != nil {
		t.Fatal(err)
	}
	if err = call(s, "teamCreate", true); !IsRefusal(err) {
		t.Fatal("rollback injection", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 == 1 {
				store = s2
			}
			errs <- call(store, "teamCreate", false)
		}(i)
	}
	wg.Wait()
	close(errs)
	ok, no := 0, 0
	for er := range errs {
		if er == nil {
			ok++
		} else if IsRefusal(er) {
			no++
		} else {
			t.Fatal(er)
		}
	}
	if ok != 1 || no != 11 {
		t.Fatalf("creates %d/%d", ok, no)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(prefix+"/member-1", initial[prefix+"/member-1"])
	if err != nil || Get(r, Key(13005, 101000)) != 14 || Get(r, 15125) == 0 {
		t.Fatal("reopened charge mismatch", err)
	}
	w, err := reopened.LoadOrCreate(prefix+"/world", initial[prefix+"/world"])
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[FourSeaTeamState](w, FourSeaTeamKey)
	if err != nil || len(p.Teams) != 1 || p.Users[1].Created != 2 {
		t.Fatal("reopened team mismatch", err)
	}
	cmd := func(store *storage.Store, id int64, op string, args gameconfig.Row) (any, error) {
		args["activityId"] = int64(866)
		var out any
		_, er := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var err error
			out, _, err = e.FourSeaTeamCommand(rs[prefix+"/world"], rs[fmt.Sprintf("%s/member-%d", prefix, id)], rs, rules, op, args)
			return err
		})
		return out, er
	}
	other, err := cmd(s, 2, "teamCreate", gameconfig.Row{"teamName": "另一船队", "firstCreateFlg": true})
	if err != nil {
		t.Fatal(err)
	}
	second := other.(map[string]any)["teamInfo"].(map[string]any)["teamId"].(int64)
	for _, id := range []int64{p.Users[1].Team, second} {
		if _, err = cmd(s, 3, "joinTeam", gameconfig.Row{"teamId": id}); err != nil {
			t.Fatal(err)
		}
	}
	errs = make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			leader := int64(1)
			if i%2 == 1 {
				store = s2
				leader = 2
			}
			_, err := cmd(store, leader, "teamApplyAgree", gameconfig.Row{"playerId": int64(3)})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	ok, no = 0, 0
	for er := range errs {
		if er == nil {
			ok++
		} else if IsRefusal(er) {
			no++
		} else {
			t.Fatal(er)
		}
	}
	if ok != 1 || no != 7 {
		t.Fatalf("cross-team approvals %d/%d", ok, no)
	}
	w, err = reopened.LoadOrCreate(prefix+"/world", initial[prefix+"/world"])
	if err != nil {
		t.Fatal(err)
	}
	p, err = readPrivate[FourSeaTeamState](w, FourSeaTeamKey)
	if err != nil {
		t.Fatal(err)
	}
	memberships := 0
	for _, team := range p.Teams {
		if team.Members[3] {
			memberships++
		}
		if team.Applicants[3] {
			t.Fatal("accepted application remains")
		}
	}
	if memberships != 1 {
		t.Fatal("double membership", memberships)
	}
	t.Log("isolated MySQL: two stores/12 competing creations, exactly one debit of six; injected debit rollback and third-store reopen verified")
	t.Log("two teams/eight approvals for one applicant: one commit, seven refusals; one durable membership and all competing applications cleared")
}
