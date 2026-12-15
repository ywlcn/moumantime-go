package progression

import (
	"encoding/json"
	"reflect"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestBudoGuessRewardRouteReceipt(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := int64(1792400000)
	engine := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	context := &message.Context{Store: store, Engine: engine, Initialize: user.Initial}
	reg := message.NewRegistry()
	(&Module{Context: context}).registerBudoGuessReward(reg)
	account := "budo-route"
	_, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.ID = 1
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 5070), 1)
		r.Set(gameplay.Key(13005, 100001), 0)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: 1, Authenticated: true}
	q := proto.Request{Sequence: 1, Module: "budo", Operation: "guessReward", Data: map[string]any{"activityId": int64(864), "stage": int64(1), "round": int64(2)}}
	out, err := reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("missing settlement accepted", err)
	}
	world := "\x00system/budo/864/1"
	_, err = store.Transaction(world, func() *storage.Role { return &storage.Role{ID: 9000000000864, Account: world} }, func(r *storage.Role) error {
		ledger := gameplay.BudoGuessSettlements{Begin: now - 100, End: now + 100, Session: 1, Rounds: map[string]*gameplay.BudoGuessRound{"1/2": {Stage: 1, Round: 2, SettledAt: now - 10, ClaimBegin: now - 5, ClaimEnd: now + 50, Players: map[int64]*gameplay.BudoGuessEntitlement{1: {Account: account, RightNum: 2, Rewards: []gameplay.BudoGuessRewardItem{{Item: 100001, Count: 7}}}}}}}
		b, er := json.Marshal(ledger)
		r.Data = map[string]json.RawMessage{gameplay.BudoGuessSettlementKey: b}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	q.Sequence = 2
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code != nil {
		t.Fatal("claim", out.Response, err)
	}
	replay, err := reg.Dispatch(session, q)
	if err != nil || replay.Response.Code != nil {
		t.Fatal("replay", err)
	}
	a, _ := json.Marshal(out.Response.Data)
	b, _ := json.Marshal(replay.Response.Data)
	var originalJSON, replayJSON any
	if json.Unmarshal(a, &originalJSON) != nil || json.Unmarshal(b, &replayJSON) != nil || !reflect.DeepEqual(originalJSON, replayJSON) {
		t.Fatal("different replay", string(a), string(b))
	}
	q.Data.(map[string]any)["round"] = int64(3)
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("changed sequence accepted", err)
	}
	q.Sequence = 3
	q.Data.(map[string]any)["round"] = int64(2)
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("new sequence duplicate accepted", err)
	}
	r, err := store.LoadOrCreate(account, func() *storage.Role { return user.Initial(account) })
	if err != nil || gameplay.Get(r, gameplay.Key(13005, 100001)) != 7 {
		t.Fatal("reward not exactly once", err)
	}
	session.RoleID = 2
	q.Sequence = 4
	out, err = reg.Dispatch(session, q)
	if err != nil || out.Response.Code == nil {
		t.Fatal("wrong role accepted", err)
	}
}
