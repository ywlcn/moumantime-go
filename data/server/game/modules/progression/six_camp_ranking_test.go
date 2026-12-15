package progression

import (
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
	"strings"
	"sync"

	"testing"
	"time"
)

func TestSixCampRankingActualScoresAndTerritory(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	acc := fmt.Sprintf("six-camp-ranking-%d", time.Now().UnixNano())
	world := acc + "-world"
	actor, err := a.Transaction(acc, func() *storage.Role { return user.Initial(acc) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 1034), true)
		r.Set(gameplay.Key(2021, 1), 101)
		r.Set(gameplay.Key(55099, 1), 10000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	worldMaker := func() *storage.Role {
		return &storage.Role{ID: actor.ID + 100, Account: world, Attributes: map[string]any{}}
	}
	_, err = a.Transaction(world, worldMaker, func(r *storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Leader: actor.ID, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: acc}}}}}
		raw, er := json.Marshal(u)
		r.Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	contexts := map[*message.Registry]*message.Context{}
	registry := func(store *storage.Store) *message.Registry {
		reg := message.NewRegistry()
		ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
		contexts[reg] = ctx
		m := &Module{Context: ctx}
		m.registerSixCampBase(reg, world)
		m.registerSixCampMilitary(reg, world)
		m.registerSixCampMovement(reg, world)
		m.registerSixCampTiles(reg, world)
		m.registerSixCampBattle(reg, world)
		m.registerSixCampReports(reg, world)
		m.registerSixCampRoster(reg, world)
		m.registerSixCampRanking(reg, world)
		return reg
	}
	ra, rb := registry(a), registry(b)
	session := &message.Session{Account: acc, RoleID: actor.ID, Authenticated: true}
	call := func(reg *message.Registry, op string, args any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "sixCamp", Operation: op, Data: args})
	}
	must := func(op string, args any) message.Result {
		out, er := call(ra, op, args)
		if er != nil || out.Response.Code != nil {
			t.Fatal(op, er, out)
		}
		return out
	}
	must("enter", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	must("syncPower", map[string]any{"activityId": 812})
	now = now.Add(10 * time.Minute)
	must("summon", map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}})
	actor, err = a.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if err != nil {
		t.Fatal(err)
	}
	home := gameplay.Get(actor, gameplay.Key(44147, 1))
	args := map[string]any{"activityId": 812, "tileTid": home}
	_, err = a.TransactionMany(map[string]func() *storage.Role{world: worldMaker, acc: func() *storage.Role { return user.Initial(acc) }}, func(rs map[string]*storage.Role) error {
		if _, er := e.SixCampTileQuery(rs[world], rs[acc], nil, "getTileDetail", gameconfig.Row(args)); er != nil {
			return er
		}
		return errors.New("abort tile initialization")
	})
	if err == nil {
		t.Fatal("tile rollback did not abort")
	}
	rolled, er := b.LoadOrCreate(world, worldMaker)
	if er != nil {
		t.Fatal(er)
	}
	for key := range rolled.Data {
		if strings.HasPrefix(key, "six-camp:tiles:") {
			t.Fatal("rolled back NPC initialization leaked")
		}
	}
	detail := must("getTileDetail", args).Response.Data.(map[string]any)
	if len(detail["defenderList"].([]any)) != 1 || gameconfig.Number(detail["defenderCount"]) < 10 {
		t.Fatal("real garrison missing", detail)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "getTileInfo", args)
			if er != nil || out.Response.Code != nil {
				t.Error(er, out)
			}
		}(i)
	}
	wg.Wait()
	count := must("tileTeamCount", map[string]any{"activityId": 812, "tileList": []any{home}}).Response.Data
	for _, bad := range []any{map[string]any{"activityId": 812, "tileTid": 999999}, map[string]any{"activityId": 812, "tileTid": 1.2}, map[string]any{"activityId": 812, "tileTid": home, "x": 1}} {
		out, er := call(ra, "getTileInfo", bad)
		if er != nil || out.Response.Code == nil {
			t.Fatal("bad tile accepted", out, er)
		}
	}
	c := open()
	defer c.Close()
	reopened, er := call(registry(c), "getTileDetail", args)
	if er != nil || reopened.Response.Code != nil {
		t.Fatal(er, reopened)
	}
	x, _ := json.Marshal(detail)
	y, _ := json.Marshal(reopened.Response.Data)
	if string(x) != string(y) {
		t.Fatal("reopen regenerated tile state")
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_TILE_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"detail": detail, "count": count, "home": home}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	var route []int64
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 && route == nil {
		path := queue[0]
		queue = queue[1:]
		from := cfg.Get("SixCampTile", path[len(path)-1])
		for _, tile := range cfg.Tables["SixCampTile"] {
			tid := tile.N("tid")
			dx, dy := tile.N("x")-from.N("x"), tile.N("y")-from.N("y")
			near := (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (from.N("y")%2 == 0 && dx == -1) || (from.N("y")%2 != 0 && dx == 1)))
			if tile.N("mapType") != 1 || seen[tid] || !near {
				continue
			}
			next := append(append([]int64{}, path...), tid)
			if gameplay.Get(actor, gameplay.Key(38147, tid)) == gameplay.Get(actor, 26147) {
				seen[tid] = true
				queue = append(queue, next)
			} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
				route = next
				break
			}
		}
	}
	if route == nil {
		t.Fatal("no actual attack route")
	}
	raw := []any{}
	for _, id := range route {
		raw = append(raw, id)
	}
	observerAccount := acc + "-observer"
	observerRole, er := a.Transaction(observerAccount, func() *storage.Role { return user.Initial(observerAccount) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 1034), true); return nil })
	if er != nil {
		t.Fatal(er)
	}
	_, er = a.Transaction(world, worldMaker, func(r *storage.Role) error {
		u, er := gameplay.ReadUnions(r)
		if er != nil {
			return er
		}
		u.Guilds[71].Members[observerRole.ID] = gameplay.UnionMember{ID: observerRole.ID, Account: observerAccount}
		raw, er := json.Marshal(u)
		r.Data["unions"] = raw
		return er
	})
	if er != nil {
		t.Fatal(er)
	}
	observerSession := &message.Session{Account: observerAccount, RoleID: observerRole.ID, Authenticated: true}
	observed, er := ra.Dispatch(observerSession, proto.Request{Sequence: 10, Module: "sixCamp", Operation: "enter", Data: map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1}})
	if er != nil || observed.Response.Code != nil {
		t.Fatal("observer entry", er, observed)
	}
	moving := must("move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw})
	now = now.Add(time.Hour)
	settled := must("ping", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	target := route[len(route)-1]
	battle := must("fight", map[string]any{"activityId": 812, "tileTid": target})
	updated, er := c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if er != nil || gameplay.Get(updated, gameplay.Key(19147, 1)) >= 10 || gameplay.Get(updated, gameplay.Key(13005, 139002)) <= 0 || gameplay.Get(updated, gameplay.Key(38147, target)) != 1 {
		t.Fatal("registered battle did not settle", er)
	}
	if len(settled.Response.Changed) == 0 {
		t.Fatal("battle lacks native changed state")
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_BATTLE_ADAPTER_FIXTURE"); p != "" {
		activityDetail, er := e.SixCampDetail(updated, 812)
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.MarshalIndent(map[string]any{"activityDetail": activityDetail, "moving": moving.Response.Data, "frame": battle.Response.Data, "changed": settled.Response.Changed, "target": target, "route": route}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	rosterArgs := map[string]any{"activityId": 812, "unionId": 71}
	roster := must("memberScoreList", rosterArgs).Response.Data.(map[string]any)
	rank := must("getMemberScoreRank", rosterArgs).Response.Data.(map[string]any)
	tiles := must("getUnionTile", rosterArgs).Response.Data.(map[string]any)
	floors := must("getFloorUnionNum", map[string]any{"activityId": 812}).Response.Data.(map[string]any)
	if len(roster["memberList"].([]any)) != 2 || gameconfig.Number(roster["memberList"].([]any)[0].(map[string]any)["score"]) != 2 || gameconfig.Number(rank["infoList"].([]any)[0].(map[string]any)["playerId"]) != actor.ID {
		t.Fatal("real battle rank missing", roster, rank)
	}

	checkRank := func(data any) {
		t.Helper()
		rows := data.(map[string]any)["infoList"].([]any)
		if len(rows) != 1 {
			t.Fatal("invented historical rows", rows)
		}
		r := gameconfig.Row(rows[0].(map[string]any))
		if r.N("memberBattleScore") != 2 || r.N("rank") != 1 || r.N("round") != 1 || r.N("floorId") != 10000 || r.N("cityScore") != int64(len(tiles["tileIds"].([]int64)))*100 {
			t.Fatal("actual ranking mismatch", r)
		}
	}
	checkRank(must("getUnionRank", rosterArgs).Response.Data)
	var rankWG sync.WaitGroup
	for i := 0; i < 12; i++ {
		rankWG.Add(1)
		go func(i int) {
			defer rankWG.Done()
			reg := ra
			if i%2 == 1 {
				reg = rb
			}
			out, er := call(reg, "getUnionRank", rosterArgs)
			if er != nil || out.Response.Code != nil {
				t.Error("concurrent ranking", er, out)
				return
			}
			checkRank(out.Response.Data)
		}(i)
	}
	rankWG.Wait()
	rankReopened := open()
	defer rankReopened.Close()
	rr := registry(rankReopened)
	result, er := call(rr, "getUnionRank", rosterArgs)
	if er != nil || result.Response.Code != nil {
		t.Fatal(er, result)
	}
	checkRank(result.Response.Data)
	if out, er := call(ra, "getUnionRank", map[string]any{"activityId": 812, "unionId": 999}); er != nil || out.Response.Code == nil {
		t.Fatal("invalid target accepted", er)
	}
	if out, er := call(ra, "getUnionRank", map[string]any{"activityId": 812, "unionId": 71, "extra": 1}); er != nil || out.Response.Code == nil {
		t.Fatal("unknown fields accepted", er)
	}

	found := false
	for _, id := range tiles["tileIds"].([]int64) {
		if id == target {
			found = true
		}
	}
	if !found {
		t.Fatal("captured real tile missing", tiles)
	}
	if gameconfig.Number(floors["floorNumInfoList"].([]any)[0].(map[string]any)["unionNum"]) != 1 {
		t.Fatal("wrong real union count", floors)
	}
	if out, er := call(ra, "memberScoreList", map[string]any{"activityId": 812, "unionId": 999}); er != nil || out.Response.Code == nil {
		t.Fatal("outside group accepted", er)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_ROSTER_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(map[string]any{"roster": roster, "rank": rank, "tiles": tiles, "floors": floors, "actorID": actor.ID, "target": target}, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	personal := must("getSelfReport", map[string]any{"activityId": 812})
	if len(personal.Response.Data.(map[string]any)["reportList"].([]map[string]any)) < 1 {
		t.Fatal("registered report empty after actual combat")
	}
	observed, er = ra.Dispatch(observerSession, proto.Request{Sequence: 11, Module: "sixCamp", Operation: "getSelfReport", Data: map[string]any{"activityId": 812}})
	if er != nil || observed.Response.Code != nil || len(observed.Response.Data.(map[string]any)["reportList"].([]map[string]any)) != 0 {
		t.Fatal("personal report leaked across accounts", er)
	}
	sawArrival := false
	for _, push := range contexts[ra].Drain(observerSession) {
		if push.OpCode == 10230002 {
			info, ok := push.Data.(map[string]any)["changeSoldierList"].([]any)[0].(gameplay.SixCampPathInfo)
			if ok && info.PlayerID == actor.ID && info.CurTile == target && info.ArriveMs == 0 {
				sawArrival = true
			}
		}
	}
	if !sawArrival {
		t.Fatal("observer session missed settled march")
	}
	if out := must("getCityReport", map[string]any{"activityId": 812}); len(out.Response.Data.(map[string]any)["cityReportList"].([]map[string]any)) != 0 {
		t.Fatal("field battle manufactured city report")
	}
	out, er := call(ra, "backHome", map[string]any{"activityId": 812})
	if er != nil || out.Response.Code == nil {
		t.Fatal("away army demobilized", er)
	}
	reversed := []any{}
	for i := len(route) - 1; i >= 0; i-- {
		reversed = append(reversed, route[i])
	}
	must("move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": reversed, "homePathList": []any{home}})
	now = now.Add(time.Hour)
	must("ping", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	updated, er = c.LoadOrCreate(acc, func() *storage.Role { return user.Initial(acc) })
	if er != nil {
		t.Fatal(er)
	}
	out, er = call(ra, "backHome", map[string]any{"activityId": 812})
	if er != nil || out.Response.Code == nil {
		t.Fatal("home troops demobilized before unification", er)
	}
	now = now.Add(8 * 24 * time.Hour)
	must("enter", map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1})
	unionReset := must("getUnionRank", rosterArgs).Response.Data.(map[string]any)
	if gameconfig.Row(unionReset["infoList"].([]any)[0].(map[string]any)).N("memberBattleScore") != 0 {
		t.Fatal("union score crossed week")
	}
	reset := must("getMemberScoreRank", rosterArgs).Response.Data.(map[string]any)
	for _, raw := range reset["infoList"].([]any) {
		if gameconfig.Number(raw.(map[string]any)["score"]) != 0 {
			t.Fatal("previous period score leaked", reset)
		}
	}
}
