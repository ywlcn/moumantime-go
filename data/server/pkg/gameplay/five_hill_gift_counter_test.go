package gameplay

import (
	"encoding/json"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFiveHillGiftSyncRejectsNegativePriorCount(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1000, 0) }}
	for _, prior := range []int64{-1, math.MinInt64} {
		actor := &storage.Role{ID: 11, Account: "buyer", Attributes: map[string]any{}}
		actor.Set(1061, 1)
		actor.Set(Key(2004, 5037), 1)
		world := &storage.Role{ID: 9000000000863, Account: "world"}
		p := FiveHillGifts{Begin: 800, End: 1200, ShowEnd: 1300, Server: 1, EnergyItem: 137012, EnergyCount: 1, Members: map[int64]FiveHillGiftMember{11: {Account: "buyer", Union: 1}}, Offers: map[int64]bool{140003432: false}, Synced: map[string]int64{"11/140003432": prior}}
		if err = writePrivate(world, fiveHillGiftKey, p); err != nil {
			t.Fatal(err)
		}
		if err = writePrivate(actor, "activity:863", &ActivityProgress{Period: 800, Joined: true, Union: 1, Buys: map[string]int64{"140003432": 0}}); err != nil {
			t.Fatal(err)
		}
		before, _ := json.Marshal([]*storage.Role{world, actor})
		if err = e.FiveHillSyncGiftPurchases(world, actor); !IsRefusal(err) {
			t.Fatalf("negative prior count %d accepted: %v", prior, err)
		}
		after, _ := json.Marshal([]*storage.Role{world, actor})
		if string(before) != string(after) {
			t.Fatal("refusal changed purchase/role state")
		}
	}
}
