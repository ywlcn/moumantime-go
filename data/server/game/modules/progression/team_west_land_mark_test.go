package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

func westMarkSetup(t *testing.T, s *storage.Store, account string, server int64) (*message.Registry, *message.Session, string) {
	t.Helper()
	now := int64(1792400000)
	world := fmt.Sprintf("\x00system/team-west-land/867/%d", server)
	_, err := s.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.ID = 1
		r.Set(1061, server)
		r.Set(gameplay.Key(2004, 8030), 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &message.Context{Store: s, Engine: &gameplay.Engine{Now: func() time.Time { return time.Unix(now, 0) }}, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: c}).registerTeamWestLandMark(reg)
	return reg, &message.Session{Account: account, RoleID: 1, Authenticated: true}, world
}
func westMarkBind(t *testing.T, s *storage.Store, world, account string) {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/team-west-land-mark.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Point gameconfig.Row `json:"point"`
	}
	if err = json.Unmarshal(b, &fixture); err != nil {
		t.Fatal(err)
	}
	fixture.Point["monster"].(map[string]any)["marked"] = false
	_, err = s.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000867, Account: world} }, func(r *storage.Role) error {
		rules, _ := json.Marshal(gameplay.TeamWestLandMarkRules{Begin: 1792399900, End: 1792403600})
		state, er := json.Marshal(gameplay.TeamWestLandExploreState{Begin: 1792399900, Teams: map[int64]*gameplay.TeamWestLandExploreTeam{1: {Members: map[int64]string{1: account}, CurrentChapter: 1, Points: map[int64]gameconfig.Row{1: fixture.Point}}}})
		r.Data = map[string]json.RawMessage{gameplay.TeamWestLandRulesKey: rules, gameplay.TeamWestLandWorldKey: state}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
}
func westMarkRequest(seq int64) proto.Request {
	return proto.Request{Sequence: seq, Module: "teamWestLand", Operation: "markMonster", Data: map[string]any{"activityId": int64(867), "chapterId": int64(1), "pointId": int64(1)}}
}

func TestTeamWestLandMarkRouteBindingReceipt(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	reg, session, world := westMarkSetup(t, s, "mark-route", 1)
	q := westMarkRequest(1)
	out, err := reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("missing period accepted", err)
	}
	westMarkBind(t, s, world, session.Account)
	q = westMarkRequest(2)
	q.Data.(map[string]any)["rules"] = true
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("client rules accepted", err)
	}
	q = westMarkRequest(3)
	q.Data.(map[string]any)["pointId"] = int64(2)
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("invented point accepted", err)
	}
	q = westMarkRequest(4)
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("real mark refused", err, out.Response.Code)
	}
	fixture, err := os.ReadFile("../../../testdata/team-west-land-mark.json")
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := json.Marshal(out.Response.Data)
	var a, b any
	_ = json.Unmarshal(actual, &a)
	_ = json.Unmarshal(fixture, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("native point changed", string(actual))
	}
	replay, err := reg.Dispatch(session, q)
	if err != nil || replay.Response.Code != nil {
		t.Fatal("idempotent replay refused", err)
	}
	q.Data.(map[string]any)["pointId"] = int64(2)
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("changed same sequence accepted", err)
	}
	out, err = reg.Dispatch(session, westMarkRequest(5))
	if err != nil || out.Response.Code == nil {
		t.Fatal("duplicate new sequence accepted", err)
	}
	session.RoleID = 2
	out, err = reg.Dispatch(session, westMarkRequest(6))
	if err != nil || out.Response.Code == nil {
		t.Fatal("wrong role accepted", err)
	}
}

func TestTeamWestLandMarkRouteMySQLConcurrent(t *testing.T) {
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
	stamp := time.Now().UnixNano()
	account := fmt.Sprintf("stage2-c-mark-route-%d", stamp)
	server := stamp / 1000000
	reg, _, world := westMarkSetup(t, s, account, server)
	reg2, _, _ := westMarkSetup(t, s2, account, server)
	westMarkBind(t, s, world, account)
	var wg sync.WaitGroup
	results := make(chan message.Result, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := reg
			if i%2 != 0 {
				r = reg2
			}
			out, er := r.Dispatch(&message.Session{Account: account, RoleID: 1, Authenticated: true}, westMarkRequest(int64(i+1)))
			results <- out
			errs <- er
		}(i)
	}
	wg.Wait()
	close(results)
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	success := 0
	for out := range results {
		if out.Response.Code == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("successful mark count", success)
	}
	reopened, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r, err := reopened.LoadOrCreate(world, func() *storage.Role { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var state gameplay.TeamWestLandExploreState
	if err = json.Unmarshal(r.Data[gameplay.TeamWestLandWorldKey], &state); err != nil {
		t.Fatal(err)
	}
	monster := gameconfig.Row(state.Teams[1].Points[1]["monster"].(map[string]any))
	if !monster.B("marked") || monster.N("leftHp") != 50 || monster.B("finderAttacked") {
		t.Fatal("mark changed combat", monster)
	}
}
