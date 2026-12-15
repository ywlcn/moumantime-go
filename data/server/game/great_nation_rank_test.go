package game_test

import (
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

func TestGreatNationActivityRankClientContract(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	r, err := store.Transaction("great-rank", func() *storage.Role { return user.Initial("great-rank") }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8019), 1)
		e.GreatDaily(r)
		r.Set(2323, 10)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	day := (now.Unix() + 28800) / 86400
	id := int64(26000) + (day-(day+3)%7)/7
	reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: e}).Registry
	s := &message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}
	out, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "activity", Operation: "getRank", Data: map[string]any{"activityId": id, "rankTid": uint16(2661)}})
	if err != nil || out.Response.Code != nil {
		t.Fatalf("rank refused: %v %v", err, out.Response.Code)
	}
	data := out.Response.Data.(map[string]any)
	list := data["list"].([]map[string]any)
	if len(list) != 6 || data["myRank"] != int64(2) || data["myValue"] != int64(10) {
		t.Fatalf("unexpected rank %v", data)
	}
	for i, row := range list {
		id := row["id"].(int64)
		if row["rank"] != int64(i+1) || id == 0 || (id < 0 && -id%1000 != 6) {
			t.Fatalf("bad client rank entry %v", row)
		}
		if i > 0 && row["score"].(int64) > list[i-1]["score"].(int64) {
			t.Fatal("rank not sorted")
		}
	}
	out, err = reg.Dispatch(s, proto.Request{Sequence: 2, Module: "activity", Operation: "getRank", Data: map[string]any{"activityId": id - 1, "rankTid": int64(2661)}})
	if err != nil || out.Response.Code == nil {
		t.Fatal("stale activity accepted")
	}
	_, err = store.Transaction(s.Account, func() *storage.Role { return user.Initial(s.Account) }, func(r *storage.Role) error { r.Set(11323, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		out, err = reg.Dispatch(s, proto.Request{Sequence: 3, Module: "greatNation", Operation: "resetRank"})
		if err != nil || out.Response.Code != nil {
			t.Fatal("settlement acknowledgement failed")
		}
	}
	role, err := store.LoadOrCreate(s.Account, func() *storage.Role { return user.Initial(s.Account) })
	if err != nil || gameplay.Get(role, 11323) != 0 || gameplay.Get(role, 15323) != now.Unix() {
		t.Fatal("acknowledgement must clear rank and store seconds, not a counter")
	}
}
