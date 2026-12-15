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

func TestSixCampVariantRoutesProjection(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 25, 23, 0, 0, 0, time.UTC) }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	actor := user.Initial("six-variant-route")
	actor.Set(5001, 29)
	actor.Set(gameplay.Key(2021, 1), 101)
	actor.Set(gameplay.Key(55099, 1), 10000)
	actor.Set(gameplay.Key(13005, 110193), 10)
	if err = e.Sync(actor); err != nil {
		t.Fatal(err)
	}
	for _, mod := range []int64{6126, 6200, 8016} {
		if gameplay.Get(actor, gameplay.Key(2004, mod)) == 0 {
			t.Fatal("real age gate did not unlock", mod)
		}
	}
	u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{222: {ID: 222, Name: "variant-route", Leader: actor.ID, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: actor.Account}}}}}
	raw, _ := json.Marshal(u)
	shared := &storage.Role{ID: 9000000000611, Account: unionAccount, Attributes: map[string]any{}, Data: map[string]json.RawMessage{"unions": raw}}
	st.LoadOrCreate(actor.Account, func() *storage.Role { return actor })
	st.LoadOrCreate(unionAccount, func() *storage.Role { return shared })
	c := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	m := &Module{Context: c}
	reg := message.NewRegistry()
	m.registerSixCampBase(reg, unionAccount)
	m.registerSixCampMilitary(reg, unionAccount)
	m.registerSixCampMovement(reg, unionAccount)
	m.registerSixCampTiles(reg, unionAccount)
	m.registerSixCampVariants(reg, unionAccount)
	m.registerSixCampUI(reg, unionAccount)
	m.registerSixCampRoster(reg, unionAccount)
	sess := &message.Session{Account: actor.Account, RoleID: actor.ID, Authenticated: true}
	seq := int64(0)
	call := func(op string, args map[string]any, good bool) message.Result {
		t.Helper()
		seq++
		out, er := reg.Dispatch(sess, proto.Request{Sequence: seq, Module: "sixCamp", Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != good {
			t.Fatalf("%s: %+v %v", op, out.Response, er)
		}
		if good {
			if _, er = c.ProjectSixCampFrame(sess, out.Response); er != nil {
				t.Fatal(er)
			}
		}
		return out
	}
	for _, id := range []int64{859, 860, 861} {
		baseReply := call("playerBaseData", map[string]any{"activityId": id}, true)
		baseData := baseReply.Response.Data.(map[string]any)
		profile, _ := gameplay.SixCampVariant(id)
		camp := gameconfig.Number(baseData["camp"])
		if camp != (profile.Map-1)*100+1 || cfg.Get("SixCampType", camp).N("city") == 0 {
			t.Fatal("native qualification popup needs the registered camp and city", id, camp)
		}
		// The native schedule opens before entering the battlefield.
		floorReply := call("getFloorUnionNum", map[string]any{"activityId": id}, true)
		floors := floorReply.Response.Data.(map[string]any)["floorNumInfoList"].([]any)
		if len(floors) != 3 || gameconfig.Number(floors[0].(map[string]any)["unionNum"]) != 1 || gameconfig.Number(floors[1].(map[string]any)["unionNum"]) != 0 {
			t.Fatal("variant schedule counts", floors)
		}
		call("enter", map[string]any{"activityId": id, "floorId": 10000, "groupId": 1}, true)
		scoreReply := call("getGroupScoreList", map[string]any{"activityId": id, "unionId": 222}, true)
		scores := scoreReply.Response.Data.(map[string]any)["groupScoreInfoList"].([]any)
		if len(scores) != 1 {
			t.Fatal("variant score response", scores)
		}
		score := gameconfig.Row(scores[0].(map[string]any))
		if score.N("floor") != 10000 || score.N("groupId") != 1 || score.N("score") != 100 || score.N("rank") != 1 {
			t.Fatal("native score fields", score)
		}
		call("getGroupScoreList", map[string]any{"activityId": id, "unionId": 223}, false)
		call("getGroupScoreList", map[string]any{"activityId": id, "unionId": 222, "score": 999}, false)
		call("syncPower", map[string]any{"activityId": id}, true)
		call("getBorrowReward", map[string]any{"activityId": id, "floorId": 10000, "groupId": 1}, false)
		call("useCavalryItem", map[string]any{"activityId": id, "useCount": 2}, true)
		call("summon", map[string]any{"activityId": id, "summonList": []any{map[string]any{"soldierType": 1, "count": 1}}}, true)
		saved, er := st.LoadOrCreate(actor.Account, func() *storage.Role { return user.Initial(actor.Account) })
		if er != nil {
			t.Fatal(er)
		}
		projected, er := e.SixCampVariantAttributes(saved, id)
		if er != nil {
			t.Fatal(er)
		}
		attrs := map[string]any{}
		for i := 0; i < len(projected); i += 2 {
			attrs[fmt.Sprint(projected[i])] = projected[i+1]
		}
		p, _ := gameplay.SixCampVariant(id)
		if gameconfig.Number(attrs["26147"]) != (p.Map-1)*100+1 || gameconfig.Number(attrs["119147"]) != 1 {
			t.Fatal("variant projected ownership", attrs)
		}
	}
}
