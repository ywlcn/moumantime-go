package progression

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFourSeaRankRewardReload(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	begin := e.RankingActivityPeriod()
	now = time.Unix(begin+100, 0)
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("fourSea-rank-test-%d", time.Now().UnixNano())
	world := "\x00test/" + account
	init := func() *storage.Role { return user.Initial(account) }
	r, err := s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(1061, 1)
		r.Set(206602004, 1)
		r.Set(gameplay.Key(13005, 101000), 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Transaction(world, func() *storage.Role { return &storage.Role{Account: world, Attributes: map[string]any{}} }, func(w *storage.Role) error {
		state := gameplay.FourSeaTeamState{Begin: begin, Users: map[int64]*gameplay.FourSeaTeamUser{r.ID: {Account: account, Server: 1, Integral: 50, IceSoul: 50, Team: 9}}, Teams: map[int64]*gameplay.FourSeaTeam{9: {ID: 9, Leader: r.ID, Members: map[int64]bool{r.ID: true}}}}
		b, er := json.Marshal(state)
		if er != nil {
			return er
		}
		if w.Data == nil {
			w.Data = map[string]json.RawMessage{}
		}
		w.Data[gameplay.FourSeaTeamKey] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: s, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	for _, op := range []string{"rankState", "getRankReward", "getCommonRankReward"} {
		reg.Register("activity", op, func(sess *message.Session, q proto.Request) (message.Result, error) {
			return m.fourSeaRankReward(sess, q, world)
		})
	}
	sess := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	call := func(op string, typ int64, success bool) message.Result {
		t.Helper()
		field := "rankType"
		if op == "getRankReward" {
			field = "rankTid"
		}
		out, er := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: "activity", Operation: op, Data: map[string]any{"activityId": int64(866), field: typ}})
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s: %v %#v", op, er, out.Response.Code)
		}
		return out
	}
	call("getRankReward", 1, false)
	now = time.Unix(begin+6*86400+1, 0)
	call("rankState", 1, true)
	call("getRankReward", 1, true)
	call("getCommonRankReward", 2, true)
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	ctx.Store = s
	r, err = s.LoadOrCreate(account, init)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(r, gameplay.Key(13005, 101000)) != 200 {
		t.Fatal("rank rewards lost")
	}
	call("getRankReward", 1, false)
	call("getCommonRankReward", 2, false)
	state := call("rankState", 2, true).Response.Data.(map[string]any)
	if state["reward"] != true || state["myRank"] != int64(1) {
		t.Fatal("claim state lost", state)
	}
	now = time.Unix(begin+7*86400+1, 0)
	call("getRankReward", 1, false)
}
