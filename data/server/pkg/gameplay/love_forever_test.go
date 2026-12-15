package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func loveFixture(t *testing.T) (*Engine, *storage.Role, []*storage.Role) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }
	w := LoveForeverWorldInitial("love-world")
	roles := []*storage.Role{}
	for i := int64(1); i <= 6; i++ {
		r := &storage.Role{ID: 700 + i, Account: fmt.Sprint("love-", i), Attributes: map[string]any{}}
		r.Set(Key(2004, 8002), 1)
		r.Set(1061, 1)
		for _, id := range []int64{157001, 157002, 157003} {
			if err := e.Grant(r, NewAward(), id, 10); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := e.LoveForever(w, r, nil, "enter", nil); err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r)
	}
	return e, w, roles
}
func TestLoveForeverGiftsMeetingsSettlementAndConsumerFixture(t *testing.T) {
	e, w, rs := loveFixture(t)
	a, b := rs[0], rs[1]
	call := func(r, p *storage.Role, op string, args gameconfig.Row) any {
		v, err := e.LoveForever(w, r, p, op, args)
		if err != nil {
			t.Fatalf("%s %v", op, err)
		}
		return v
	}
	sent := call(a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(1), "blessing": "佳期如梦", "doubleCheck": false})
	if Get(a, Key(13005, 157003)) != 9 || Get(a, Key(13005, 157006)) != 1 || Get(b, Key(13005, 157000)) != 100 {
		t.Fatal("gift assets not exact")
	}
	bag := call(b, nil, "lookGiftBag", nil)
	friend := call(a, nil, "getFriendById", gameconfig.Row{"targetId": b.ID})
	call(b, nil, "getGiftBag", nil)
	if Get(b, Key(13005, 157006)) != 1 {
		t.Fatal("gift bag not real inventory")
	}
	if _, err := e.LoveForever(w, b, nil, "getGiftBag", nil); !IsRefusal(err) {
		t.Fatal("duplicate bag", err)
	}
	state, _ := e.loveWorld(w)
	sid := int64(0)
	for id := range state.Shows {
		sid = id
	}
	show := call(a, nil, "getShowDetail", gameconfig.Row{"showId": sid})
	if _, err := e.LoveForever(w, rs[2], nil, "getMeetingReward", gameconfig.Row{"showId": sid, "idx": int64(0)}); !IsRefusal(err) {
		t.Fatal("non-owner reward", err)
	}
	if _, err := e.LoveForever(w, a, nil, "joinShow", gameconfig.Row{"showId": sid, "attendAll": true}); !IsRefusal(err) {
		t.Fatal("batch gate", err)
	}
	join := call(rs[2], nil, "joinShow", gameconfig.Row{"showId": sid, "attendAll": false})
	for _, r := range []*storage.Role{rs[3], rs[4], rs[5], a} {
		call(r, nil, "joinShow", gameconfig.Row{"showId": sid, "attendAll": false})
	}
	for lv := int64(0); lv < 3; lv++ {
		call(a, nil, "getMeetingReward", gameconfig.Row{"showId": sid, "idx": lv})
	}
	if Get(a, Key(13005, 157000)) != 6 || Get(a, Key(13005, 101000)) != 7 {
		t.Fatal("owner reward")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 19, 12, 6, 0, 0, time.UTC) }
	settle := call(b, nil, "getSettleShowReward", nil)
	if Get(b, Key(13005, 157000)) != 106 || Get(b, Key(13005, 101000)) != 6 {
		t.Fatal("catchup awards")
	}
	call(b, nil, "getSettleShowReward", nil)
	if Get(b, Key(13005, 101000)) != 6 {
		t.Fatal("duplicate catchup")
	}
	if _, err := e.LoveForever(w, a, nil, "like", nil); !IsRefusal(err) {
		t.Fatal("early like")
	}
	detail, err := e.GenericActivityDetail(a, 855)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := e.LoveForeverSnapshot(w, b.ID)
	if path := os.Getenv("LOVE_WIRE_OUT"); path != "" {
		raw, _ := json.Marshal(map[string]any{"detail": detail, "snapshot": snapshot, "friend": friend, "bag": bag, "send": sent, "show": show, "join": join, "settle": settle})
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC) }
	call(a, nil, "like", nil)
	if _, err := e.LoveForever(w, a, nil, "like", nil); !IsRefusal(err) {
		t.Fatal("duplicate like")
	}
}

func TestLoveForeverBatchDailyAndWeeklyBounds(t *testing.T) {
	e, w, rs := loveFixture(t)
	a, b, v := rs[0], rs[1], rs[2]
	call := func(r, p *storage.Role, op string, args gameconfig.Row) any {
		out, err := e.LoveForever(w, r, p, op, args)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return out
	}
	call(a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(4)})
	world, _ := e.loveWorld(w)
	ids := []int64{}
	for id := range world.Shows {
		ids = append(ids, id)
	}
	for _, id := range ids[:3] {
		call(v, nil, "joinShow", gameconfig.Row{"showId": id, "attendAll": false})
		call(a, nil, "getMeetingReward", gameconfig.Row{"showId": id, "idx": int64(0)})
	}
	batch := call(v, nil, "joinShow", gameconfig.Row{"showId": ids[3], "attendAll": true}).(map[string]any)
	if batch["successJoinMeetingCount"] != int64(1) || Get(v, 3182) != 4 || Get(v, 2182) != e.Sec()*1000 {
		t.Fatal("batch attendance or timestamp", batch)
	}
	reward := call(a, nil, "getMeetingRewardBatch", nil).(map[string]any)
	if reward["count"] != int64(1) || Get(a, 13182) != 4 {
		t.Fatal("batch claim", reward)
	}
	if _, err := e.LoveForever(w, a, nil, "getMeetingRewardBatch", nil); !IsRefusal(err) {
		t.Fatal("duplicate batch", err)
	}
	call(a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(6)})
	if _, err := e.LoveForever(w, a, b, "sendGift", gameconfig.Row{"targetPlayerId": b.ID, "giftId": int64(157003), "giftNum": int64(1)}); !IsRefusal(err) {
		t.Fatal("daily cap", err)
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC) }
	call(v, nil, "syncData", nil)
	if Get(v, 1182) != 0 || Get(v, 3182) != 4 {
		t.Fatal("daily reset erased period progress")
	}
	e.Now = func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }
	if err := e.LoveForeverProject(v); err != nil {
		t.Fatal(err)
	}
	if Get(v, 3182) != 0 || Get(v, 13182) != 0 {
		t.Fatal("previous week objective reused")
	}
	call(v, nil, "enter", nil)
	state, _ := e.loveWorld(w)
	if len(state.Shows) != 0 || state.Members[v.ID].Attend != 0 {
		t.Fatal("world week reset")
	}
}
