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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLycheeRankConcurrentPersistAndWindows(t *testing.T) { testLycheeRank(t, false) }
func TestLycheeRankOfficialHandlers(t *testing.T)            { testLycheeRank(t, true) }
func testLycheeRank(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 10, 11, 0, 0, 0, time.FixedZone("UTC+8", 28800))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" && !formal {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && !formal {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("lychee-combat-%d", time.Now().UnixNano())
	world := "\x00test/" + prefix
	unions := world + "/union"
	if formal {
		world = lycheeWorldAccount
		unions = unionAccount
	}
	registry := gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{}}
	members := []*storage.Role{}
	for i := 0; i < 4; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		guild := int64(7654322)
		level := int64(1)
		if i == 0 {
			guild = 7654321
			level = 1000
		}
		r, er := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
			r.Set(gameplay.Key(2004, 6140), true)
			r.Set(1052, guild)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), level)
			r.Set(gameplay.Key(13005, 101000), 30)
			r.Set(gameplay.Key(13005, 170006), 10)
			r.Set(gameplay.Key(13005, 170002), 3)
			r.Set(gameplay.Key(13005, 100007), 10000)
			r.Set(gameplay.Key(13005, 170012), 2)
			return e.Sync(r)
		})
		if er != nil {
			t.Fatal(er)
		}
		members = append(members, r)
		if registry.Guilds[guild] == nil {
			registry.Guilds[guild] = &gameplay.UnionData{ID: guild, Name: fmt.Sprintf("actual-union-%d", guild), Leader: r.ID, Created: now.Add(-40 * 24 * time.Hour).Unix(), Members: map[int64]gameplay.UnionMember{}}
		}
		registry.Guilds[guild].Members[r.ID] = gameplay.UnionMember{ID: r.ID, Account: acc, Job: 1, Joined: now.Add(-40 * 24 * time.Hour).Unix()}
	}
	initUnion := func() *storage.Role {
		return &storage.Role{ID: 9000000000765, Account: unions, Attributes: map[string]any{}}
	}
	_, err = a.Transaction(unions, initUnion, func(r *storage.Role) error {
		raw, er := json.Marshal(registry)
		r.Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	contexts := []*message.Context{}
	makeReg := func(store *storage.Store) *message.Registry {
		ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
		contexts = append(contexts, ctx)
		m := &Module{Context: ctx}
		reg := message.NewRegistry()
		if formal {
			m.RegisterHandlers(reg)
		} else {
			m.registerLycheeCombatWorld(reg, world, unions, initUnion)
			m.registerLycheeRankWorld(reg, world, unions, initUnion)
			m.registerLycheeBoostWorld(reg, world, unions, initUnion)
			m.registerLycheeFoundationWorld(reg, world, unions, initUnion)
			m.registerLycheeRoomWorld(reg, world, unions, initUnion)
		}
		return reg
	}
	ra, rb := makeReg(a), makeReg(b)
	session := &message.Session{Account: members[0].Account, RoleID: members[0].ID, Authenticated: true}
	call := func(reg *message.Registry, op string, data any) message.Result {
		out, er := reg.Dispatch(session, proto.Request{Sequence: 101, Module: "lychee", Operation: op, Data: data})
		if er != nil {
			t.Error(er)
		}
		return out
	}
	must := func(op string, data any) any {
		out := call(ra, op, data)
		if out.Response.Code != nil {
			t.Fatalf("%s: %+v", op, out.Response)
		}
		return out.Response.Data
	}
	must("enter", map[string]any{"index": 0, "enterFlag": true})
	must("donate", map[string]any{"type": 1, "count": 1})
	must("donate", map[string]any{"type": 2, "count": 2})
	now = now.Add(26 * time.Hour)
	before := must("enter", map[string]any{"index": 0, "enterFlag": true})
	for _, bad := range []any{map[string]any{"soldierType": 5}, map[string]any{"soldierType": 1, "targetUnionId": 7654321}, map[string]any{"soldierType": 1, "targetUnionId": 999}, map[string]any{"soldierType": 1, "other": 1}} {
		if call(ra, "matchEnemy", bad).Response.Code == nil {
			t.Fatal("invalid match accepted", bad)
		}
	}
	concurrent := func(op string, data any) any {
		var wg sync.WaitGroup
		var successes atomic.Int64
		var mu sync.Mutex
		var result any
		start := make(chan struct{})
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				reg := ra
				if i%2 == 1 {
					reg = rb
				}
				out := call(reg, op, data)
				if out.Response.Code == nil {
					successes.Add(1)
					mu.Lock()
					result = out.Response.Data
					mu.Unlock()
				}
			}(i)
		}
		close(start)
		wg.Wait()
		if successes.Load() != 1 {
			t.Fatalf("%s atomic successes=%d", op, successes.Load())
		}
		return result
	}
	must("speedUp", map[string]any{"itemId": 170002, "cnt": 2})
	match := concurrent("matchEnemy", map[string]any{"soldierType": 1, "targetUnionId": nil})
	enemies := match.(map[string]any)["enemyList"].([]gameplay.LycheeEnemy)
	if len(enemies) != 3 {
		t.Fatal("not actual roster", enemies)
	}
	concurrent("buyReplenishment", int64(3))
	first := concurrent("fight", map[string]any{"soldierType": 1, "targetRoleId": enemies[0].RoleID})
	if !first.(map[string]any)["win"].(bool) {
		t.Fatal("strong actual squad lost")
	}
	concurrent("buyReplenishment", int64(1))
	second := must("fight", map[string]any{"soldierType": 1, "targetRoleId": enemies[1].RoleID})
	third := must("fight", map[string]any{"soldierType": 1, "targetRoleId": enemies[2].RoleID})
	if first.(map[string]any)["fightInfo"].(gameplay.LycheeFightInfo).SoldierType != 1 {
		t.Fatal("resume soldier missing")
	}
	if third.(map[string]any)["accAddScore"] != int64(300) {
		t.Fatal(third)
	}
	after := must("enter", map[string]any{"index": 0, "enterFlag": false})
	for _, raw := range after.(map[string]any)["unionInfoList"].([]any) {
		u := raw.(map[string]any)
		for _, old := range before.(map[string]any)["unionInfoList"].([]any) {
			v := old.(map[string]any)
			if u["unionId"] == v["unionId"] {
				diff := u["lineInfo"].(map[string]any)["leftLyChee"].(int64) - v["lineInfo"].(map[string]any)["leftLyChee"].(int64)
				want := int64(750)
				if u["unionId"] == int64(7654322) {
					want = -1500
				}
				if diff != want {
					t.Fatalf("cargo %d want %d", diff, want)
				}
			}
		}
	}
	saved, err := b.LoadOrCreate(session.Account, func() *storage.Role { return user.Initial(session.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(13005, 101000)) != 30 {
		t.Fatal("supply/reward asset", gameplay.Get(saved, gameplay.Key(13005, 101000)))
	}
	notices := []any{}
	for _, ctx := range contexts {
		for _, p := range ctx.Drain(session) {
			if p.OpCode == 61130104 {
				t.Fatal("origin received double-applied fight push")
			}
		}
		peer := &message.Session{Account: session.Account, RoleID: session.RoleID, Authenticated: true}
		for _, p := range ctx.Drain(peer) {
			if p.OpCode == 61130104 {
				notices = append(notices, p.Data)
			}
		}
	}
	if len(notices) != 3 {
		t.Fatal("second window missing updates", len(notices))
	}
	info := must("getEnergyBuyInfo", session.RoleID)
	if len(info.(map[string]any)["buyInfoList"].([]gameplay.LycheeSupply)) != 2 {
		t.Fatal(info)
	}
	if call(rb, "matchEnemy", map[string]any{"soldierType": 1, "targetUnionId": nil}).Response.Code == nil {
		t.Fatal("reused guerrilla")
	}
	if call(rb, "fight", map[string]any{"soldierType": 1, "targetRoleId": enemies[2].RoleID}).Response.Code == nil {
		t.Fatal("repeated fight")
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_COMBAT_FIXTURE"); p != "" && !formal {
		raw, er := json.MarshalIndent(map[string]any{"before": before, "match": match, "first": first, "second": second, "third": third, "after": after, "info": info, "notices": notices}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

	parseRank := func(raw any) []map[string]any {
		var parsed struct {
			RankInfo []map[string]any `json:"rankInfo"`
		}
		if er := json.Unmarshal([]byte(raw.(map[string]any)["rankList"].(string)), &parsed); er != nil {
			t.Fatal(er)
		}
		return parsed.RankInfo
	}
	rank1 := must("getRank", map[string]any{"rankType": 1, "group": nil})
	if rank1.(map[string]any)["myValue"] != "300" {
		t.Fatal("actual personal score", rank1)
	}
	rank4 := must("getRank", map[string]any{"rankType": 4})
	if rank4.(map[string]any)["myValue"] != "230" {
		t.Fatal("actual construction", rank4)
	}
	rank6 := must("getRank", map[string]any{"rankType": 6})
	if rank6.(map[string]any)["myValue"] != "2" {
		t.Fatal("actual speed usage", rank6)
	}
	rank5 := must("getRank", map[string]any{"rankType": 5})
	if len(parseRank(rank5)) != 2 {
		t.Fatal("fabricated signup", rank5)
	}
	if call(ra, "getRankReward", int64(3)).Response.Code == nil || call(ra, "worship", nil).Response.Code == nil {
		t.Fatal("premature reward")
	}
	now = now.Add(9 * time.Hour)
	rewardRoom := must("enter", map[string]any{"index": 0, "enterFlag": false})
	base := must("getBaseData", nil).(gameplay.LycheeBase)
	rank3 := must("getRank", map[string]any{"rankType": 3, "group": base.GroupIndex})
	if len(parseRank(rank3)) != 2 {
		t.Fatal("settlement real unions", rank3)
	}
	rank2 := must("getRank", map[string]any{"rankType": 2})
	if len(parseRank(rank2)) != 2 {
		t.Fatal("real aggregate", rank2)
	}
	score := must("getScoreDetail", map[string]any{"unionId": 7654321})
	if len(score.(map[string]any)["scoreInfoList"].([]any)) != 1 {
		t.Fatal("round history", score)
	}
	if score.(map[string]any)["scoreInfoList"].([]any)[0].(map[string]any)["arrive"] != false {
		t.Fatal("unfinished route marked arrived")
	}
	reward := concurrent("getRankReward", int64(3))
	oldSession := session
	session = &message.Session{Account: members[3].Account, RoleID: members[3].ID, Authenticated: true}
	worship := concurrent("worship", nil)
	worshipSaved, er := b.LoadOrCreate(session.Account, func() *storage.Role { return user.Initial(session.Account) })
	if er != nil || gameplay.Get(worshipSaved, 4307) != base.StageTimeList[base.Round-1] {
		t.Fatal("worship tag", er)
	}
	session = oldSession
	claimed := must("getBaseData", nil).(gameplay.LycheeBase)
	if len(claimed.RankStateList) != 2 || !claimed.RankStateList[1].State {
		t.Fatal("claim state absent", claimed)
	}
	if call(ra, "getRankReward", int64(2)).Response.Code == nil {
		t.Fatal("invalid reward type")
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_RANK_FIXTURE"); p != "" && !formal {
		raw, er := json.MarshalIndent(map[string]any{"base": base, "claimed": claimed, "rank1": rank1, "rank2": rank2, "rank3": rank3, "rank4": rank4, "rank5": rank5, "rank6": rank6, "score": score, "reward": reward, "worship": worship, "room": rewardRoom, "config": e.LycheeRankBackendConfigs()}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

	// Settled results must survive rename and dissolution of actual guilds.
	originalUnion, er := a.LoadOrCreate(unions, initUnion)
	if er != nil {
		t.Fatal(er)
	}
	originalRaw := append([]byte(nil), originalUnion.Data["unions"]...)
	ranked := parseRank(rank3)
	winnerID := int64(ranked[0]["baseData"].(map[string]any)["unionId"].(float64))
	secondID := int64(ranked[1]["baseData"].(map[string]any)["unionId"].(float64))
	changeUnions := func(remove bool) {
		_, er := a.Transaction(unions, initUnion, func(r *storage.Role) error {
			v, er := gameplay.ReadUnions(r)
			if er != nil {
				return er
			}
			if remove {
				delete(v.Guilds, winnerID)
			} else {
				v.Guilds[winnerID].Name = "renamed after settlement"
			}
			raw, er := json.Marshal(v)
			if er != nil {
				return er
			}
			r.Data["unions"] = raw
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
	}
	changeUnions(false)
	renamed := parseRank(must("getRank", map[string]any{"rankType": 3, "group": base.GroupIndex}))
	if renamed[0]["baseData"].(map[string]any)["name"] != ranked[0]["baseData"].(map[string]any)["name"] {
		t.Fatal("settled name rewritten")
	}
	changeUnions(true)
	for _, member := range members {
		if gameplay.Get(member, 1052) == secondID {
			session = &message.Session{Account: member.Account, RoleID: member.ID, Authenticated: true}
			break
		}
	}
	remaining := must("getRank", map[string]any{"rankType": 3, "group": base.GroupIndex})
	if remaining.(map[string]any)["myRank"] != int64(2) || len(parseRank(remaining)) != 2 {
		t.Fatal("settled ranks rewritten after dissolution", remaining)
	}
	detailsDeleted := must("getScoreDetail", map[string]any{"unionId": winnerID})
	if len(detailsDeleted.(map[string]any)["scoreInfoList"].([]any)) != 1 {
		t.Fatal("dissolved winner history hidden")
	}
	roomDeleted := must("enter", map[string]any{"index": 0, "enterFlag": false}).(map[string]any)
	foundWinner := false
	for _, view := range roomDeleted["unionInfoList"].([]any) {
		u := view.(map[string]any)
		if u["unionId"] == winnerID {
			foundWinner = true
			if u["name"] != ranked[0]["baseData"].(map[string]any)["name"] || u["masterId"].(int64) <= 0 {
				t.Fatal("archived winner identity lost")
			}
		}
	}
	if !foundWinner {
		t.Fatal("Reward room omitted dissolved champion")
	}
	_, er = a.Transaction(unions, initUnion, func(r *storage.Role) error { r.Data["unions"] = originalRaw; return nil })
	if er != nil {
		t.Fatal(er)
	}
	session = oldSession

	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" || formal {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := makeReg(c)
	if call(rc, "getRankReward", int64(3)).Response.Code == nil {
		t.Fatal("reopened reward duplicate")
	}
	preserved := call(rc, "getScoreDetail", map[string]any{"unionId": 7654321})
	if preserved.Response.Code != nil || len(preserved.Response.Data.(map[string]any)["scoreInfoList"].([]any)) != 1 {
		t.Fatal("reopen lost standings")
	}
	// Each following week is actually entered during its battle phase; no
	// intermediate unplayed round is synthesized.
	for base.Round < 4 {
		now = now.Add(7*24*time.Hour - 9*time.Hour)
		entered := call(rc, "enter", map[string]any{"index": 0, "enterFlag": true})
		if entered.Response.Code != nil {
			t.Fatal(entered.Response.Code)
		}
		now = now.Add(9 * time.Hour)
		state := call(rc, "getBaseData", nil)
		if state.Response.Code != nil {
			t.Fatal(state.Response.Code)
		}
		base = state.Response.Data.(gameplay.LycheeBase)
	}
	// Cumulative true combat contribution survives week rollover.
	finalPersonal := call(rc, "getRank", map[string]any{"rankType": 1})
	if finalPersonal.Response.Code != nil || finalPersonal.Response.Data.(map[string]any)["myValue"] != "300" {
		t.Fatal("cumulative contribution lost")
	}
	finalReward := call(rc, "getRankReward", int64(1))
	if finalReward.Response.Code != nil {
		t.Fatal("final personal reward", finalReward.Response.Code)
	}
	if call(rc, "getRankReward", int64(1)).Response.Code == nil {
		t.Fatal("duplicate final reward")
	}
	finalDetails := call(rc, "getScoreDetail", map[string]any{"unionId": 7654321})
	if finalDetails.Response.Code != nil || len(finalDetails.Response.Data.(map[string]any)["scoreInfoList"].([]any)) != 3 {
		t.Fatal("multiweek score archive lost")
	}
	now = now.Add(7*24*time.Hour - 9*time.Hour)
	nextSeason := call(rc, "getRank", map[string]any{"rankType": 1})
	if nextSeason.Response.Code != nil || nextSeason.Response.Data.(map[string]any)["myValue"] != "0" {
		t.Fatal("old season score leaked")
	}

}
