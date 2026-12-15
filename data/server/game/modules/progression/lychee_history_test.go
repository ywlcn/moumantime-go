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

func TestLycheeHistoryConcurrentPersistAndWindows(t *testing.T) { testLycheeHistory(t, false) }
func TestLycheeHistoryOfficialHandlers(t *testing.T)            { testLycheeHistory(t, true) }
func testLycheeHistory(t *testing.T, formal bool) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 13, 0, 0, 0, time.FixedZone("UTC+8", 28800))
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
			return e.Sync(r)
		})
		if er != nil {
			t.Fatal(er)
		}
		members = append(members, r)
		if registry.Guilds[guild] == nil {
			registry.Guilds[guild] = &gameplay.UnionData{ID: guild, Leader: r.ID, Created: now.Add(-40 * 24 * time.Hour).Unix(), Members: map[int64]gameplay.UnionMember{}}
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
			m.registerLycheeHistoryWorld(reg, world, unions, initUnion)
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
	attack := must("getUnionAttackInfo", int64(7654321))
	defend := must("getUnionDefendInfo", int64(7654322))
	checkTotal := func(raw any, want int64) {
		list := raw.(map[string]any)["infoList"].([]any)
		if len(list) != 1 {
			t.Fatal("history grouping", list)
		}
		players := list[0].(map[string]any)["playerAttackInfoList"].([]any)
		if len(players) != 1 || players[0].(map[string]any)["playerId"] != session.RoleID || players[0].(map[string]any)["lycheeCnt"] != want {
			t.Fatal("history totals", players, want)
		}
	}
	checkTotal(attack, 750)
	checkTotal(defend, 1500)
	logs := must("getLogList", map[string]any{"unionId": 7654321, "type": 1})
	if len(logs.(map[string]any)["logsList"].([]gameplay.LycheeFightLog)) != 3 {
		t.Fatal("lost fight log", logs)
	}
	if call(ra, "getLogList", map[string]any{"unionId": 7654322, "type": 2}).Response.Code == nil {
		t.Fatal("foreign private logs visible")
	}
	oldSession := session
	session = &message.Session{Account: members[1].Account, RoleID: members[1].ID, Authenticated: true}
	defenseLogs := must("getLogList", map[string]any{"unionId": 7654322, "type": 2})
	session = oldSession
	if len(defenseLogs.(map[string]any)["logsList"].([]gameplay.LycheeFightLog)) != 3 {
		t.Fatal("defense log missing")
	}
	if call(ra, "getUnionAttackInfo", int64(999)).Response.Code == nil {
		t.Fatal("imaginary history union")
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_HISTORY_FIXTURE"); p != "" && !formal {
		raw, er := json.MarshalIndent(map[string]any{"attack": attack, "defend": defend, "logs": logs, "defenseLogs": defenseLogs}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	saved, err := b.LoadOrCreate(session.Account, func() *storage.Role { return user.Initial(session.Account) })
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, gameplay.Key(13005, 101000)) != 21 {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") == "" || formal {
		a.Close()
	}
	c := open()
	defer c.Close()
	rc := makeReg(c)
	reopened := call(rc, "enter", map[string]any{"index": 0, "enterFlag": false})
	if reopened.Response.Code != nil {
		t.Fatal(reopened.Response)
	}
	state := reopened.Response.Data.(map[string]any)["playerInfo"].(map[string]any)
	if state["guerrillaCnt"].([]int64)[0] != 1 {
		t.Fatal("reopen lost match")
	}
	if out := call(rc, "matchEnemy", map[string]any{"soldierType": 1, "targetUnionId": int64(7654322)}); out.Response.Code != nil {
		t.Fatal(out.Response)
	}
	persisted := call(rc, "getUnionAttackInfo", int64(7654321))
	if persisted.Response.Code != nil {
		t.Fatal(persisted.Response)
	}
	checkTotal(persisted.Response.Data, 750)
	resume := call(rc, "enter", map[string]any{"index": 0, "enterFlag": false})
	fightInfo := resume.Response.Data.(map[string]any)["playerInfo"].(map[string]any)["fightInfo"].(gameplay.LycheeFightInfo)
	if fightInfo.SoldierType != 1 || fightInfo.FightType != 1 {
		t.Fatal("raid resume state missing", fightInfo)
	}
	paid, er := c.LoadOrCreate(session.Account, func() *storage.Role { return user.Initial(session.Account) })
	if er != nil || gameplay.Get(paid, gameplay.Key(13005, 170006)) != 9 {
		t.Fatal("raid debit", er)
	}
	// The defender is reloaded and locked at fight time, not trusted from the
	// earlier match snapshot. A stronger real squad must cause an actual defeat.
	_, er = c.Transaction(members[1].Account, func() *storage.Role { return user.Initial(members[1].Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2022, 102001), 1000)
		return e.Sync(r)
	})
	if er != nil {
		t.Fatal(er)
	}
	_, er = c.Transaction(session.Account, func() *storage.Role { return user.Initial(session.Account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2022, 102001), 1)
		return e.Sync(r)
	})
	if er != nil {
		t.Fatal(er)
	}
	lost := call(rc, "fight", map[string]any{"soldierType": 1, "targetRoleId": members[1].ID})
	if lost.Response.Code != nil || lost.Response.Data.(map[string]any)["win"].(bool) || lost.Response.Data.(map[string]any)["fightInfo"].(gameplay.LycheeFightInfo).Energy != 0 {
		t.Fatal("defeat not authoritative", lost.Response.Code, lost.Response.Data)
	}
	if call(rc, "buyReplenishment", int64(3)).Response.Code == nil {
		t.Fatal("ended encounter supply accepted")
	}
	failedLog := call(rc, "getLogList", map[string]any{"unionId": 7654321, "type": 1})
	logList := failedLog.Response.Data.(map[string]any)["logsList"].([]gameplay.LycheeFightLog)
	if len(logList) != 4 || logList[3].KillCnt != 0 || logList[3].AddCnt != 0 {
		t.Fatal("defeat history missing", logList)
	}
	now = now.Add(7 * 24 * time.Hour)
	reset := call(rc, "enter", map[string]any{"index": 0, "enterFlag": false})
	if reset.Response.Code != nil || reset.Response.Data.(map[string]any)["playerInfo"].(map[string]any)["guerrillaCnt"].([]int64)[0] != 0 {
		t.Fatal("round leaked", reset.Response)
	}
	cleared := call(rc, "getUnionAttackInfo", int64(7654321))
	if cleared.Response.Code != nil || len(cleared.Response.Data.(map[string]any)["infoList"].([]any)) != 0 {
		t.Fatal("history crosses round")
	}

}
