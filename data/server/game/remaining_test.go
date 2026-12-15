package game_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestRemainingTaskTransactions(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *storage.Store {
		s, err := storage.New(dir)
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			s, err = storage.OpenConfig(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	now := time.Now()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := fmt.Sprintf("remaining-%d", time.Now().UnixNano())
	init := func() *storage.Role { return user.Initial(account) }
	ctx := &message.Context{Engine: e, Store: s, Initialize: user.Initial}
	reg := game.New(ctx).Registry
	sess := &message.Session{Account: account, Authenticated: true}
	load := func() *storage.Role {
		r, err := s.LoadOrCreate(account, init)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	change := func(fn func(*storage.Role) error) {
		t.Helper()
		if _, err := s.Transaction(account, init, fn); err != nil {
			t.Fatal(err)
		}
	}
	call := func(mod, op string, data any, ok bool) any {
		t.Helper()
		before := load()
		res, err := reg.Dispatch(sess, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: data})
		if err != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("%s.%s: code=%v err=%v", mod, op, res.Response.Code, err)
		}
		if !ok && !reflect.DeepEqual(before, load()) {
			t.Fatalf("%s.%s changed state on refusal", mod, op)
		}
		return res.Response.Data
	}
	call("mate", "releaseRecord", nil, true)
	call("pvp", "getMatchList", nil, false)
	call("assist", "peopleChange", nil, false)
	change(func(r *storage.Role) error {
		for _, id := range []int64{902, 149, 403} {
			r.Set(gameplay.Key(2004, id), 1)
		}
		r.Set(gameplay.Key(13005, 100000), 1200)
		r.Set(gameplay.Key(13005, 101000), 1000)
		r.Set(gameplay.Key(13005, 110065), 10)
		r.Set(4066, 5)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1000)
		r.Set(gameplay.Key(8022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		return e.Sync(r)
	})
	history := gameplay.Get(load(), 24001)
	if history <= 0 {
		t.Fatal("missing authoritative power")
	}
	call("role", "updateDt", []any{int64(24001), int64(900000000)}, false)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(2022, 102001), 20); return e.Sync(r) })
	if gameplay.Get(load(), 24001) != history || gameplay.Get(load(), 62099) >= history {
		t.Fatal("history power lost or current power not recalculated")
	}
	change(func(r *storage.Role) error { r.Set(gameplay.Key(2022, 102001), 1000); return e.Sync(r) })
	call("pvp", "getMatchList", nil, true)
	var matches []gameplay.PVPMatch
	if err := json.Unmarshal(load().Data["pvp:matches"], &matches); err != nil || len(matches) != 5 {
		t.Fatal("invalid pvp matches", err)
	}
	call("pvp", "fight", map[string]any{"targetId": 123456}, false)
	for _, m := range matches {
		call("pvp", "fight", map[string]any{"targetId": m.RoleID}, true)
		call("pvp", "fight", map[string]any{"targetId": m.RoleID}, false)
	}
	if gameplay.Get(load(), 6064) != 5 {
		t.Fatal("pvp fight condition")
	}
	call("pvp", "match", nil, true)
	if err := json.Unmarshal(load().Data["pvp:matches"], &matches); err != nil {
		t.Fatal(err)
	}
	change(func(r *storage.Role) error { r.Set(gameplay.Key(13005, 101037), 0); return nil })
	call("pvp", "fight", map[string]any{"targetId": matches[0].RoleID}, false)
	call("pvp", "getRecords", nil, true)
	call("mate", "unlock", map[string]any{"tid": 103000}, true)
	call("mate", "unlock", map[string]any{"tid": 103000}, false)
	call("mate", "giveGift", map[string]any{"tid": 103001, "giftItem": 110065, "count": 1}, false)
	call("mate", "giveGift", map[string]any{"tid": 103000, "giftItem": 110065, "count": 10}, true)
	call("mate", "giveGift", map[string]any{"tid": 103000, "giftItem": 110065, "count": 1}, false)
	if gameplay.Get(load(), gameplay.Key(2023, 103000)) != 10 {
		t.Fatal("mate charm condition")
	}
	call("assist", "peopleChange", nil, true)
	call("assist", "peopleChange", nil, false)
	for i := 0; i < 10; i++ {
		call("assist", "select", map[string]any{"count": 1, "auto": false}, true)
		call("assist", "select", map[string]any{"count": 1, "auto": false}, false)
		if i == 0 {
			call("assist", "replace", map[string]any{"selectSlot": 101}, true)
		} else {
			call("assist", "dismiss", map[string]any{"selectSlots": []any{int64(101)}}, true)
		}
		call("assist", "dismiss", map[string]any{"selectSlots": []any{int64(101)}}, false)
	}
	if gameplay.Get(load(), 9093) != 10 || gameplay.Get(load(), 28093) != 2 {
		t.Fatal("selection count or credits")
	}
	call("assist", "learnLvUp", nil, false)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(13005, 110126), 2)
		r.Set(gameplay.Key(13005, 110173), 2)
		r.Set(gameplay.Key(13005, 110178), 2)
		r.Set(gameplay.Key(13005, 110021), 1)
		r.Set(gameplay.Key(3020, 402), 1)
		r.Set(gameplay.Key(2020, 402), 1)
		r.Set(gameplay.Key(4020, 402), 10)
		return e.Sync(r)
	})
	attackBefore := gameplay.Get(load(), gameplay.Key(4099, 102001))
	use := func(id, count int64, ids, counts []any, ok bool) {
		t.Helper()
		call("item", "useItem", map[string]any{"tid": id, "count": count, "arg1": ids, "arg2": counts}, ok)
	}
	use(110126, 2, []any{int64(102002)}, []any{int64(2)}, false)
	use(110126, 2, []any{int64(102001)}, []any{int64(1)}, false)
	use(110126, 2, []any{int64(102001)}, []any{int64(2)}, true)
	if gameplay.Get(load(), gameplay.Key(10022, 102001)) != 4000 || gameplay.Get(load(), gameplay.Key(4099, 102001)) <= attackBefore {
		t.Fatal("consumable failed to affect combat")
	}
	use(110126, 1, []any{int64(102001)}, []any{int64(1)}, false)
	use(110173, 2, []any{int64(102001)}, []any{}, false)
	use(110173, 2, []any{}, []any{}, true)
	use(110178, 1, []any{int64(999)}, []any{}, false)
	foodBefore := gameplay.Get(load(), gameplay.Key(13005, cfg.Get("Build", 402).N("res_tid")))
	use(110178, 1, []any{int64(402)}, []any{}, true)
	if gameplay.Get(load(), gameplay.Key(13005, cfg.Get("Build", 402).N("res_tid"))) <= foodBefore {
		t.Fatal("work card produced nothing")
	}
	use(110021, 1, []any{}, []any{}, true)
	// Enter a known battle day of the local fourteen-day schedule.
	day := (now.Unix() + 28800) / 86400
	now = time.Unix(((day/14+1)*14+2)*86400-28800+3600, 0)
	change(func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6010), 1); return e.Sync(r) })
	call("worldConflict", "getSchedule", nil, true)
	call("worldConflict", "battle", map[string]any{"targetId": int64(9999)}, false)
	for i := 0; i < 5; i++ {
		call("worldConflict", "battle", map[string]any{"targetId": int64(1001)}, true)
	}
	if gameplay.Get(load(), 13193) != 5 || gameplay.Get(load(), 3193) != 5 {
		t.Fatal("world battle counts")
	}
	call("worldConflict", "battle", map[string]any{"targetId": int64(1001)}, false)
	call("task", "comFinish", []any{int64(501), int64(502), int64(503)}, true)
	claimBefore := gameplay.Get(load(), gameplay.Key(13005, 101000))
	call("task", "comFinish", []any{int64(501), int64(502), int64(503)}, true)
	if gameplay.Get(load(), gameplay.Key(13005, 101000)) != claimBefore {
		t.Fatal("duplicate world rewards")
	}
	call("worldConflict", "worship", nil, true)
	call("worldConflict", "worship", nil, false)
	day = (now.Unix() + 28800) / 86400
	monday := day - (day+3)%7 + 7
	now = time.Unix(monday*86400-28800+3600, 0)
	change(func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8019), 1)
		r.Set(gameplay.Key(2004, 114), 1)
		r.Set(gameplay.Key(13005, 110065), 10)
		r.Set(gameplay.Key(13005, 101037), 20)
		return e.Sync(r)
	})
	activity := e.ActivityMain(load())[0].(map[string]any)["activityId"].(int64)
	call("activity", "detail", map[string]any{"activityId": activity}, true)
	call("activity", "getConditionRewards", map[string]any{"activityId": activity, "idList": []any{int64(101)}}, false)
	call("mate", "giveGift", map[string]any{"tid": int64(103000), "giftItem": int64(110065), "count": int64(10)}, true)
	if gameplay.Get(load(), 2323) != 100 {
		t.Fatal("great nation did not observe real charm gain", gameplay.Get(load(), 2323))
	}
	call("activity", "getConditionRewards", map[string]any{"activityId": activity, "idList": []any{int64(101), int64(102), int64(103), int64(104), int64(105)}}, true)
	call("activity", "getConditionRewards", map[string]any{"activityId": activity, "idList": []any{int64(101)}}, false)
	if gameplay.Get(load(), gameplay.Key(16323, 1)) != 5 {
		t.Fatal("theme chests not counted")
	}
	call("role", "updateDt", []any{int64(2323), int64(1000000)}, false)
	now = now.Add(24 * time.Hour)
	call("greatNation", "enter", map[string]any{"id": activity}, true)
	if gameplay.Get(load(), 7323) != 1 || gameplay.Get(load(), 10323) != 1 || gameplay.Get(load(), 2323) != 0 {
		t.Fatal("great nation first daily settlement")
	}
	for i := 0; i < 2; i++ {
		call("climb", "fight", map[string]any{"rank": int64(1000), "count": int64(5), "targetId": int64(-1000001)}, true)
	}
	if gameplay.Get(load(), 2323) != 1000 {
		t.Fatal("great nation did not count real climb attempts", gameplay.Get(load(), 2323))
	}
	now = now.Add(24 * time.Hour)
	call("pvp", "getMatchList", nil, true)
	if gameplay.Get(load(), 7323) != 2 || gameplay.Get(load(), 10323) != 2 {
		t.Fatal("great nation streak settlement")
	}
	call("task", "comFinish", []any{int64(911), int64(921)}, true)
	change(func(r *storage.Role) error { r.Set(5020, now.Unix()); return nil })
	now = now.Add(400 * time.Minute)
	use(110178, 1, []any{int64(402)}, []any{}, true)
	if gameplay.Get(load(), 2323) < 100 {
		t.Fatal("production minutes did not score")
	}
	call("activity", "getConditionRewards", map[string]any{"activityId": activity, "idList": []any{int64(301), int64(302), int64(303), int64(304), int64(305)}}, true)
	call("task", "comFinish", []any{int64(901)}, true)
	if gameplay.Get(load(), 20064) != 0 || gameplay.Get(load(), 6064) != 5 {
		t.Fatal("pvp daily reset/history")
	}
	before := load()
	s.Close()
	s = open()
	ctx.Store = s
	if !reflect.DeepEqual(before, load()) {
		t.Fatal("structured state did not survive reopening")
	}
}
