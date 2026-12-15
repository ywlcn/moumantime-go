package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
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

func TestActivityFrameworkAllRoutesAndPersistence(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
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
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	ra := game.New(&message.Context{Store: a, Initialize: user.Initial, Engine: e}).Registry
	rb := game.New(&message.Context{Store: b, Initialize: user.Initial, Engine: e}).Registry
	account := fmt.Sprintf("activity-framework-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	r, err := a.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	session := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	mutate := func(fn func(*storage.Role)) {
		t.Helper()
		_, err := a.Transaction(account, initial, func(r *storage.Role) error { fn(r); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func() *storage.Role {
		t.Helper()
		r, err := a.LoadOrCreate(account, initial)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	call := func(reg *message.Registry, op string, data any) (message.Result, error) {
		return reg.Dispatch(session, proto.Request{Sequence: 1, Module: "activity", Operation: op, Data: data})
	}
	check := func(op string, data any, success bool) {
		t.Helper()
		out, err := call(ra, op, data)
		if err != nil || (out.Response.Code == nil) != success {
			t.Fatal(op, out.Response.Code, err)
		}
	}

	concurrent := func(op string, data any, want int) {
		t.Helper()
		var wg sync.WaitGroup
		results := make(chan bool, 8)
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				reg := ra
				if i%2 != 0 {
					reg = rb
				}
				out, err := call(reg, op, data)
				if err != nil {
					t.Error(err)
				}
				results <- err == nil && out.Response.Code == nil
			}(i)
		}
		wg.Wait()
		close(results)
		n := 0
		for ok := range results {
			if ok {
				n++
			}
		}
		if n != want {
			t.Fatal(op, "success count", n, want)
		}
	}

	req := func(id int64, fields map[string]any) map[string]any {
		if fields == nil {
			fields = map[string]any{}
		}
		fields["activityId"] = id
		return fields
	}
	condition := func(id int64, options ...any) map[string]any {
		return map[string]any{"conditionId": id, "optionList": options}
	}
	mallSelect := func(id int64, index int64) map[string]any {
		return map[string]any{"mallId": id, "selectItem": []any{map[string]any{"index": int64(0), "selectIndex": index}}}
	}
	check("buyMall", req(802, map[string]any{"mallId": int64(1), "count": int64(1)}), false)
	mutate(func(r *storage.Role) {
		for _, mod := range []int64{1003, 5019, 1010, 5070, 8029, 6127, 5037, 5031} {
			r.Set(gameplay.Key(2004, mod), 1)
		}
		r.Set(5001, 5)
		r.Set(1052, 12345)
		r.Set(1051, 1)
		r.Set(2052, "activity fixture")
		r.Set(gameplay.Key(13005, 101000), 2000)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
	})
	check("getFundsAward", req(801, nil), true) // only level 5; level 10 must not block it
	check("getFundsAward", req(801, nil), false)
	check("buyMall", req(801, map[string]any{"mallId": int64(1), "count": int64(1)}), true)
	check("getFundsAward", req(801, nil), true) // late purchase claims only advanced tier
	check("getFundsAward", req(801, nil), false)
	check("setConditionOptionRewards", req(802, condition(1, int64(0), int64(0))), true)
	check("batchSetConditionOptionRewards", req(802, map[string]any{"conditionOptionRewardList": []any{condition(1, int64(1), int64(0))}}), true)
	check("clienttrigger", req(802, map[string]any{"progress": int64(2)}), false)
	check("clienttrigger", req(802, map[string]any{"progress": int64(1)}), true)
	concurrent("getConditionRewards", req(802, map[string]any{"idList": []any{int64(1)}}), 1)
	check("setConditionOptionRewards", req(802, condition(1, int64(0), int64(0))), false)
	check("optionalGiftSelect", req(802, map[string]any{"mallSelectItemsMsg": mallSelect(1, 0)}), true)
	check("optionalGiftBatchSelect", req(802, map[string]any{"mallSelectItemsMsgList": []any{mallSelect(1, 1)}}), true)
	before := gameplay.Get(load(), gameplay.Key(13005, 101000))
	check("optionalGiftBatchSelect", req(802, map[string]any{"mallSelectItemsMsgList": []any{mallSelect(1, 0), mallSelect(999, 0)}}), false)
	concurrent("buyMall", req(802, map[string]any{"mallId": int64(1), "count": int64(1)}), 3)
	if gameplay.Get(load(), gameplay.Key(13005, 110066)) != 4 {
		t.Fatal("failed option batch changed selected prize")
	}
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != before-15 {
		t.Fatal("mall charged wrong count")
	}
	concurrent("adBuy", req(802, map[string]any{"mallId": int64(2), "buyCount": int64(1)}), 1)
	check("buyMall", req(802, map[string]any{"mallId": int64(2), "count": int64(1)}), false)
	check("battleFundConditionOptionReward", req(808, map[string]any{"conditionId": int64(1), "level": int64(1), "grids": []any{int64(1), int64(0)}}), true)
	check("batchBattleFundConditionOptionReward", req(808, map[string]any{"list": []any{map[string]any{"conditionId": int64(2), "level": int64(1), "grids": []any{int64(0), int64(0)}}}}), true)
	check("getBattlePassRewards", req(808, map[string]any{"idList": []any{int64(1)}}), true)
	check("buyMall", req(808, map[string]any{"mallId": int64(1), "count": int64(1)}), true)
	check("getBattlePassRewards", req(808, map[string]any{"idList": []any{int64(1), int64(2)}}), false)
	check("getBattlePassRewards", req(808, map[string]any{"idList": []any{int64(1)}}), true)
	check("getBattlePassRewards", req(808, map[string]any{"idList": []any{int64(1)}}), false)
	check("triggerGift", req(803, map[string]any{"extendParam": int64(1), "triggerReason": int64(1)}), true)
	check("triggerGift", req(803, map[string]any{"extendParam": int64(1), "triggerReason": int64(1)}), false)
	check("optionalGiftSelect", req(803, map[string]any{"mallSelectItemsMsg": mallSelect(1, 0)}), true)
	check("buyMall", req(803, map[string]any{"mallId": int64(1), "count": int64(1)}), true)
	check("syncFormation", map[string]any{"activity": int64(804), "index": int64(1)}, true)
	check("syncFormation", map[string]any{"activity": int64(804), "index": int64(0)}, false)
	check("setReplaceIndex", req(807, map[string]any{"index": int64(1)}), true)
	check("setReplaceIndex", req(807, map[string]any{"index": int64(2)}), false)
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 144001), int64(9007199254740991)) })
	balance := gameplay.Get(load(), gameplay.Key(13005, 101000))
	check("buyMall", req(807, map[string]any{"mallId": int64(1), "count": int64(1)}), false)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != balance {
		t.Fatal("failed prize retained activity debit")
	}
	mutate(func(r *storage.Role) { r.Set(gameplay.Key(13005, 144001), 0) })
	check("buyMall", req(807, map[string]any{"mallId": int64(1), "count": int64(1)}), true)
	check("getGroupInfo", int64(802), true)
	check("joinUnionInfo", req(802, nil), true)
	check("getUnionRankInfo", req(802, map[string]any{"rankTid": int64(101), "unionId": int64(12345), "onlyLeader": false}), true)
	check("getUnionRechargeNameList", req(802, nil), true)
	check("getUnionRechargeRewardNameList", req(802, map[string]any{"conditionId": int64(2)}), true)
	concurrent("upvote", req(802, map[string]any{"rankTid": int64(101)}), 1)
	check("getRankReward", req(802, map[string]any{"rankTid": int64(101)}), false)
	// Daily reset allows the ad exactly once again, without resetting weekly claims.
	now = now.Add(24 * time.Hour)
	check("adBuy", req(802, map[string]any{"mallId": int64(2), "buyCount": int64(1)}), true)
	check("getConditionRewards", req(802, map[string]any{"idList": []any{int64(1)}}), false)
	now = time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	concurrent("getRankReward", req(802, map[string]any{"rankTid": int64(101)}), 1)
	check("getCommonRankReward", req(802, map[string]any{"rankType": int64(101), "param": int64(0)}), false)
	check("getCommonRankReward", req(804, map[string]any{"rankType": int64(801), "param": int64(0)}), true)
	check("syncFormation", map[string]any{"activity": int64(804), "index": int64(1)}, false)
	mutate(func(r *storage.Role) { r.Set(5001, 20) })
	out, er := call(ra, "getRank", req(802, map[string]any{"rankTid": int64(101)}))
	if er != nil || out.Response.Code != nil || out.Response.Data.(*gameplay.RankResult).MyValue != 5 {
		t.Fatal("settled score was not frozen", er)
	}
	c := open()
	defer c.Close()
	saved, err := c.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved.Data["activity:802"]) != string(load().Data["activity:802"]) {
		t.Fatal("activity persistence mismatch")
	}
	// Next period resets flags, choices and paid rights; prior period cannot grant again.
	now = now.Add(24 * time.Hour)
	check("detail", req(802, nil), true)
	if gameplay.Get(load(), gameplay.Key(5017, 802*10000+101)) != 0 || gameplay.Get(load(), gameplay.Key(17063, 801*10000+7*10)) != 0 {
		t.Fatal("period leaked vote or entitlement")
	}
	check("getConditionRewards", req(802, map[string]any{"idList": []any{int64(1)}}), false)
}
