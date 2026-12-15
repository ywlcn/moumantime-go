package progression

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestWonderlandBossNativeDurable(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, er = storage.OpenConfig(path)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
		}
		return s
	}
	store := open()
	defer func() { store.Close() }()
	prefix := fmt.Sprintf("wonder-boss-native-%d", time.Now().UnixNano())
	world := prefix + "-w"
	accounts := []string{prefix + "-a", prefix + "-b"}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for _, account := range accounts {
		makers[account] = func() *storage.Role { return user.Initial(account) }
	}
	roles, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		guild := &gameplay.UnionData{ID: 777, Name: "native boss test", Leader: rs[accounts[0]].ID, Members: map[int64]gameplay.UnionMember{}}
		for _, account := range accounts {
			r := rs[account]
			r.Set(gameplay.Key(2004, 6160), 1)
			r.Set(gameplay.Key(2004, 116), 1)
			r.Set(1061, 1)
			r.Set(5015, 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
			r.Set(gameplay.Key(13005, 170120), 100)
			r.Set(gameplay.Key(13005, 101000), 0)
			guild.Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: account, Job: 1}
		}
		raw, er := json.Marshal(&gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{777: guild}})
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: c}
	reg := message.NewRegistry()
	m.registerWonderlandFoundation(reg, world)
	m.registerActivityRankList(reg, world)
	sessions := []*message.Session{}
	for _, account := range accounts {
		sessions = append(sessions, &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true})
	}
	seq := int64(1)
	call := func(index int, op string, args any, want bool) (map[string]any, proto.Request) {
		t.Helper()
		seq++
		q := proto.Request{Sequence: seq, Module: "wonderland", Operation: op, Data: args}
		out, er := reg.Dispatch(sessions[index], q)
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: err=%v code=%v", op, er, out.Response.Code)
		}
		if !want {
			return nil, q
		}
		return out.Response.Data.(map[string]any), q
	}
	drain := func(index int) map[int][]any {
		t.Helper()
		out := map[int][]any{}
		for _, p := range c.Drain(sessions[index]) {
			out[p.OpCode] = append(out[p.OpCode], p.Data)
		}
		return out
	}
	first, _ := call(0, "enterActivity", map[string]any{"activityId": 819}, true)
	boss := gameconfig.Number(first["bossData"].(map[string]any)["monsterId"])
	if boss != 1001 {
		t.Fatal("native type3 monster", boss)
	}
	second, _ := call(1, "enterActivity", map[string]any{"activityId": 819}, true)
	if gameconfig.Number(second["bossNum"]) != 1 {
		t.Fatal("boss entry snapshot", second)
	}
	enter := map[string]any{"activityId": 819, "type": 2, "position": nil, "islandId": nil, "bossId": boss}
	for i := range accounts {
		out, _ := call(i, "battleFieldEnter", enter, true)
		if len(out["bossMember"].([]any)) != 2 || gameconfig.Number(out["power"]) <= 0 {
			t.Fatal("late entrant eligibility/power", out)
		}
		drain(i)
	}
	attack := map[string]any{"activityId": 819, "type": 1, "targetUserId": boss, "unionUserId": nil, "autoFlag": false}
	out, request := call(1, "battleFieldOperate", attack, true)
	if gameconfig.Number(out["battleResult"].(map[string]any)["damage"]) <= 0 {
		t.Fatal("real boss damage")
	}
	beforeReplay := drain(0)
	if len(beforeReplay[28885]) != 1 {
		t.Fatal("peer attack push", beforeReplay)
	}
	hit := beforeReplay[28885][0].(map[string]any)["attackResult"].([]any)[0].(map[string]any)
	if gameconfig.Number(hit["unionTotalDamage"]) <= 0 {
		t.Fatal("native union damage field", hit)
	}
	now = now.Add(2 * time.Second)
	replay, er := reg.Dispatch(sessions[1], request)
	if er != nil || replay.Response.Code != nil {
		t.Fatal("receipt replay", er, replay.Response.Code)
	}
	if len(drain(0)) != 0 {
		t.Fatal("replay published events")
	}
	_, er = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, er := e.WonderlandGuardian(rs[world], rs[accounts[0]], "battleFieldOperate", 819, 1, 0, boss, gameplay.WonderlandPosition{})
		if er != nil {
			return er
		}
		return errors.New("forced rollback")
	})
	if er == nil {
		t.Fatal("rollback missing")
	}
	call(0, "battleFieldOperate", attack, true)
	now = now.Add(2 * time.Second)
	// Two independent sessions contend for the one remaining real guild attack.
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	for i := range accounts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			q := proto.Request{Sequence: 100 + int64(i), Module: "wonderland", Operation: "battleFieldOperate", Data: attack}
			r, er := reg.Dispatch(sessions[i], q)
			results <- er == nil && r.Response.Code == nil
		}(i)
	}
	wg.Wait()
	close(results)
	success := 0
	for yes := range results {
		if yes {
			success++
		}
	}
	if success != 1 {
		t.Fatal("duplicate final settlement", success)
	}
	pushes := drain(0)
	if len(pushes[28887]) != 1 {
		t.Fatal("actual kill push", pushes)
	}
	if gameconfig.Number(pushes[28886][len(pushes[28886])-1].(map[string]any)["bossData"].(map[string]any)["blood"]) != 0 {
		t.Fatal("dead boss snapshot")
	}
	main := e.WonderlandMain(roles[accounts[0]]).(map[string]any)
	day := (now.Unix()+28800)/86400 - (gameconfig.Number(main["beginTime"])/1000+28800)/86400
	ranked, er := reg.Dispatch(sessions[0], proto.Request{Sequence: 150, Module: "rank", Operation: "list", Data: map[string]any{"activityId": 819, "rankType": 1613, "bigRankType": day}})
	if er != nil || ranked.Response.Code != nil {
		t.Fatal("native boss rank route", er, ranked.Response.Code)
	}
	if ranked.Response.Data.(*gameplay.ActivityRankListResult).RankMsg.MyValue != "1" {
		t.Fatal("actual completed boss rank", ranked.Response.Data)
	}
	claim := func(index int, want bool) {
		t.Helper()
		seq++
		q := proto.Request{Sequence: seq, Module: "activity", Operation: "getRankReward", Data: map[string]any{"activityId": 819, "rankTid": 1613, "param": strconv.FormatInt(day, 10)}}
		r, er := m.wonderlandRankReward(sessions[index], q, world, "getRankReward")
		if er != nil || (r.Response.Code == nil) != want {
			t.Fatal("boss daily reward", er, r.Response.Code)
		}
	}
	claim(0, true)
	store.Close()
	store = open()
	c.Store = store
	state, er := store.LoadOrCreate(accounts[0], makers[accounts[0]])
	if er != nil {
		t.Fatal(er)
	}
	peer, er := store.LoadOrCreate(accounts[1], makers[accounts[1]])
	if er != nil {
		t.Fatal(er)
	}
	if gameplay.Get(state, gameplay.Key(13005, 170120))+gameplay.Get(peer, gameplay.Key(13005, 170120)) != 197 || gameplay.Get(state, gameplay.Key(13005, 101000))+gameplay.Get(peer, gameplay.Key(13005, 101000)) != 2 {
		t.Fatal("real cost/reward rollback/reopen")
	}
	drain(0)
	drain(1)
	// A dissolved guild must not produce a new encounter, and the needed probe
	// must not mutate even its supplied snapshot.
	snapshot, er := store.LoadOrCreate(world, makers[world])
	if er != nil {
		t.Fatal(er)
	}
	snapshot.Data["unions"] = json.RawMessage(`{"Guilds":{}}`)
	priorNow := now
	now = now.Add(24 * time.Hour)
	beforeProbe, _ := json.Marshal(snapshot)
	needed, er := e.WonderlandBossTimerNeeded(snapshot)
	if er != nil || needed {
		t.Fatal("dissolved guild timer", needed, er)
	}
	afterProbe, _ := json.Marshal(snapshot)
	if string(beforeProbe) != string(afterProbe) {
		t.Fatal("timer probe mutated snapshot")
	}
	generated, er := e.WonderlandBossAdvance(snapshot)
	if er != nil || len(generated) != 0 {
		t.Fatal("dissolved guild encounter", generated, er)
	}
	now = priorNow
	now = now.Add(24 * time.Hour)
	if er = advanceWonderlandBossTimer(context.Background(), c, world); er != nil {
		t.Fatal(er)
	}
	daily := drain(0)
	if len(daily[28888]) != 1 || len(daily[28886]) != 1 {
		t.Fatal("automatic day expiry/spawn", daily)
	}
	if er = advanceWonderlandBossTimer(context.Background(), c, world); er != nil {
		t.Fatal(er)
	}
	if len(drain(0)) != 0 {
		t.Fatal("repeated timer push")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if er = advanceWonderlandBossTimer(cancelled, c, world); !errors.Is(er, context.Canceled) {
		t.Fatal("cancelled timer", er)
	}
	call(0, "battleFieldEnter", enter, true)
	drain(0)
	now = time.Unix(gameconfig.Number(main["endTime"])/1000, 0)
	if er = advanceWonderlandBossTimer(context.Background(), c, world); er != nil {
		t.Fatal(er)
	}
	if ended := drain(0); len(ended[28888]) != 1 {
		t.Fatal("end-of-activity leave", ended)
	}
	claim(1, true)
	claim(1, false)
	cleared := drain(1)
	dots := cleared[28929]
	if len(dots) == 0 || len(dots[len(dots)-1].(map[string]any)["bossRewardDays"].([]int64)) != 0 {
		t.Fatal("settlement-period reward red dot", cleared)
	}
}
