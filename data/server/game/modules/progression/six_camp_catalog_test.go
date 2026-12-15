package progression

import (
	"encoding/json"
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestSixCampCatalogRegisteredRoutes(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 6, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	actor := user.Initial("six-catalog-routes")
	actor.Set(5001, 29)
	actor.Set(gameplay.Key(13005, 101000), 100000)
	if err = e.Sync(actor); err != nil {
		t.Fatal(err)
	}
	guild := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{222: {ID: 222, Name: "六营验证", Leader: actor.ID, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: actor.Account}}}}}
	raw, _ := json.Marshal(guild)
	shared := &storage.Role{ID: 9000000000611, Account: unionAccount, Attributes: map[string]any{}, Data: map[string]json.RawMessage{"unions": raw}}
	store.LoadOrCreate(actor.Account, func() *storage.Role { return actor })
	store.LoadOrCreate(unionAccount, func() *storage.Role { return shared })
	c := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: c}
	reg := message.NewRegistry()
	m.registerActivities(reg)
	m.registerActivityRankList(reg, unionAccount)
	m.registerSixCampFloorAward(reg, unionAccount)
	sess := &message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}
	seq := int64(0)
	call := func(module, op string, args map[string]any, good bool) message.Result {
		t.Helper()
		seq++
		out, err := reg.Dispatch(sess, proto.Request{Sequence: seq, Module: module, Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != good {
			t.Fatalf("%s.%s %+v %v", module, op, out.Response, err)
		}
		return out
	}
	for _, id := range []int64{812, 815, 859, 860, 861} {
		args := map[string]any{"activityId": id, "mallId": int64(1), "count": int64(1)}
		out := call("activity", "buyMall", args, true)
		if len(out.Pushes) == 0 {
			t.Fatal("purchase missed detail refresh")
		}
		replay, err := reg.Dispatch(sess, proto.Request{Sequence: seq, Module: "activity", Operation: "buyMall", Data: args})
		if err != nil || replay.Response.Code != nil {
			t.Fatal("purchase replay", err)
		}
		r, _ := store.LoadOrCreate(actor.Account, func() *storage.Role { return actor })
		progress := map[string]any{}
		_ = json.Unmarshal(r.Data[fmt.Sprintf("activity:%d", id)], &progress)
		call("activity", "buyMall", map[string]any{"activityId": id, "mallId": 1, "count": 100}, false)
	}
	for _, id := range []int64{859, 860, 861} {
		_, err = store.TransactionMany(map[string]func() *storage.Role{unionAccount: func() *storage.Role { return shared }, actor.Account: func() *storage.Role { return actor }}, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampVariantCommand(rs[unionAccount], rs[actor.Account], "enter", gameconfig.Row{"activityId": id, "floorId": int64(10000), "groupId": int64(1)})
			if er != nil {
				return er
			}
			key := fmt.Sprintf("six-camp-variant:%d:world", id)
			var world gameplay.SixCampVariantWorld
			if er = json.Unmarshal(rs[unionAccount].Data[key], &world); er != nil {
				return er
			}
			world.Players[actor.ID].Merit = 100
			raw, er := json.Marshal(world)
			if er != nil {
				return er
			}
			rs[unionAccount].Data[key] = raw
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		call("sixCamp", "gainFloorAward", map[string]any{"activityId": id, "floorId": int64(10001)}, false)
		call("sixCamp", "gainFloorAward", map[string]any{"activityId": id, "floorId": int64(10000)}, true)
		call("sixCamp", "gainFloorAward", map[string]any{"activityId": id, "floorId": int64(10000)}, false)
		out := call("activity", "getConditionRewards", map[string]any{"activityId": id, "idList": []any{int64(12601)}}, true)
		if len(out.Pushes) == 0 {
			t.Fatal("claim missed detail")
		}
		call("activity", "getConditionRewards", map[string]any{"activityId": id, "idList": []any{int64(12601)}}, false)
		p, _ := gameplay.SixCampVariant(id)
		call("rank", "list", map[string]any{"activityId": id, "rankType": int64(1), "bigRankType": p.Kind}, true)
		call("rank", "list", map[string]any{"activityId": id, "rankType": int64(1), "bigRankType": int64(0)}, false)
		call("activity", "rankState", map[string]any{"activityId": id, "rankType": int64(1)}, true)
		call("activity", "getCommonRankReward", map[string]any{"activityId": id, "rankType": int64(1)}, false)
	}
	// Native sixCamp.Main retains type147 while selecting peak activity815.
	for _, kind := range []int64{1, 2} {
		alias := call("rank", "list", map[string]any{"activityId": int64(815), "rankType": kind, "bigRankType": int64(147)}, true)
		canonical := call("rank", "list", map[string]any{"activityId": int64(815), "rankType": kind, "bigRankType": int64(227)}, true)
		a, _ := json.Marshal(alias.Response.Data)
		b, _ := json.Marshal(canonical.Response.Data)
		if string(a) != string(b) {
			t.Fatal("peak rank aliases differ")
		}
	}
	call("rank", "list", map[string]any{"activityId": int64(815), "rankType": int64(1), "bigRankType": int64(999)}, false)
	// Base six-camp settlement uses the same frozen standings for its native
	// partition0 promotion preview and normal partition147 reward route.
	start := now.Unix() - (now.Unix()+8*3600)%86400
	// This fixture starts on Monday; compute the same UTC+8 weekly epoch.
	day := (now.Unix() + 28800) / 86400
	start = (day-(day+3)%7)*86400 - 28800
	_, err = store.TransactionMany(map[string]func() *storage.Role{unionAccount: func() *storage.Role { return shared }, actor.Account: func() *storage.Role { return actor }}, func(rs map[string]*storage.Role) error {
		v := gameplay.SixCampWorld{Period: start, Unions: map[int64]*gameplay.SixCampRegistration{222: {UnionID: 222, Group: 1, Camp: 1}}, EnteredUnion: map[int64]int64{actor.ID: 222}}
		b, er := json.Marshal(v)
		if er != nil {
			return er
		}
		rs[unionAccount].Data["six-camp:world"] = b
		rs[actor.Account].Set(gameplay.Key(2005, 139002), 100)
		ledger, er := json.Marshal(gameplay.SixCampScoreLedger{Period: start, Score: 100})
		if er != nil {
			return er
		}
		rs[actor.Account].Data["six-camp:score"] = ledger
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("rank", "list", map[string]any{"activityId": int64(812), "rankType": int64(2), "bigRankType": int64(0)}, true)
	call("activity", "getCommonRankReward", map[string]any{"activityId": int64(812), "rankType": int64(1)}, false)
	now = time.Unix(start+144*3600, 0)
	for _, kind := range []int64{1, 2} {
		call("activity", "rankState", map[string]any{"activityId": int64(812), "rankType": kind}, true)
		out := call("activity", "getCommonRankReward", map[string]any{"activityId": int64(812), "rankType": kind}, true)
		if len(out.Pushes) != 1 {
			t.Fatal("rank claim missed detail refresh")
		}
		call("activity", "getCommonRankReward", map[string]any{"activityId": int64(812), "rankType": kind}, false)
	}
}
