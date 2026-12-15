package progression

import (
	"encoding/json"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestChaosCompletionShopPreservesWorldTasksOnReplay(t *testing.T) {
	f := newAstrologyFixture(t)
	m := &Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}
	reg := message.NewRegistry()
	m.registerActivities(reg)
	f.mutate(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8022), 1)
		r.Set(gameplay.Key(13005, 101000), 100000)
		return nil
	})
	actor, err := f.store.LoadOrCreate(f.s.Account, func() *storage.Role { return user.Initial(f.s.Account) })
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.e.ActivityDetail(actor, 818)
	if err != nil {
		t.Fatal(err)
	}
	common := d.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	begin, _ := message.Integer(common["mainConfig"].(map[string]any)["beginTime"])
	period := begin/1000 - 86400
	// Chaos main starts one day after the shared weekly period.
	world := &storage.Role{ID: 9000000000611, Account: unionAccount, Attributes: map[string]any{}, Data: map[string]json.RawMessage{}}
	write := func(key string, v any) {
		raw, er := json.Marshal(v)
		if er != nil {
			t.Fatal(er)
		}
		world.Data[key] = raw
	}
	write("unions", &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{10: {ID: 10, Members: map[int64]gameplay.UnionMember{actor.ID: {ID: actor.ID, Account: actor.Account}}}}})
	write("chaos-journey:city:v1", &gameplay.ChaosJourneyCityBook{Period: period, Guilds: map[int64]*gameplay.ChaosJourneyCityGuild{10: {ID: 10, Members: map[int64]string{actor.ID: actor.Account}}}})
	write("chaos-journey:city-battle:v1", &gameplay.ChaosCityBattleBook{Period: period, Contributions: map[int64]map[int64]int64{10: {actor.ID: 7000}}})
	if _, err = f.store.LoadOrCreate(unionAccount, func() *storage.Role { return world }); err != nil {
		t.Fatal(err)
	}
	request := proto.Request{Sequence: 501, Module: "activity", Operation: "buyMall", Data: map[string]any{"activityId": int64(818), "mallId": int64(40001), "count": int64(1)}}
	var balance int64
	for attempt := 0; attempt < 2; attempt++ {
		res, er := reg.Dispatch(f.s, request)
		if er != nil || res.Response.Code != nil {
			t.Fatalf("purchase %d: %+v %v", attempt, res, er)
		}
		found := false
		for _, push := range res.Pushes {
			if push.OpCode != 1002 {
				continue
			}
			for _, detail := range push.Data.(map[string]any)["activityDataList"].([]any) {
				for _, data := range detail.(map[string]any)["conditionDataList"].([]any) {
					row := data.(map[string]any)
					if row["conditionId"] == int64(58201) {
						found = true
						if row["value"] != "7" {
							t.Fatalf("alliance progress reset: %+v", row)
						}
					}
				}
			}
		}
		if !found {
			t.Fatal("missing world task refresh")
		}
		saved, er := f.store.LoadOrCreate(f.s.Account, func() *storage.Role { return user.Initial(f.s.Account) })
		if er != nil {
			t.Fatal(er)
		}
		current := gameplay.Get(saved, gameplay.Key(13005, 101000))
		if attempt == 0 {
			balance = current
		} else if current != balance {
			t.Fatal("replay debited twice")
		}
	}
}

func TestExpandedActivityTaskRoutesAndPush(t *testing.T) {
	f := newAstrologyFixture(t)
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: f.store, Engine: f.e, Initialize: user.Initial}}
	m.registerActivities(reg)
	f.mutate(func(r *storage.Role) error {
		for _, id := range []int64{5150, 8012, 8022} {
			r.Set(gameplay.Key(2004, id), 1)
		}
		r.Set(gameplay.Key(13005, 171301), 100)
		_, err := f.e.Transport(r, "draw", 1, 1, false, nil)
		return err
	})
	seq := int64(100)
	call := func(op string, data any) message.Result {
		t.Helper()
		seq++
		res, err := reg.Dispatch(f.s, proto.Request{Sequence: seq, Module: "activity", Operation: op, Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	result := call("getConditionRewards", map[string]any{"activityId": int64(847), "idList": []any{int64(47001)}})
	if result.Response.Code != nil || len(result.Pushes) == 0 {
		t.Fatal("claim did not return detail refresh", result)
	}
	result = call("getConditionRewards", map[string]any{"activityId": int64(847), "idList": []any{int64(47001)}})
	if result.Response.Code == nil {
		t.Fatal("duplicate claimed")
	}
	result = call("detailList", []any{map[string]any{"activityId": int64(818)}, map[string]any{"activityId": int64(817)}})
	if result.Response.Code != nil || len(result.Pushes) == 0 {
		t.Fatal("world detail batch failed", result)
	}
	rows := result.Pushes[0].Data.(map[string]any)["activityDataList"].([]any)
	if len(rows) != 2 {
		t.Fatal("missing batch detail")
	}
	result = call("getConditionRewards", map[string]any{"activityId": int64(818), "idList": []any{int64(58201)}})
	if result.Response.Code == nil {
		t.Fatal("unearned alliance claim")
	}
	result = call("detail", map[string]any{"activityId": int64(818)})
	if result.Response.Code != nil {
		t.Fatal("refusal broke connection", result)
	}
}
