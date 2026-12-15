package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRocketCompletionShopPioneerGate(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _, _ := e.RocketWindow()
	for _, row := range completionShopRows(841) {
		actor := &storage.Role{ID: 1, Account: "rocket-shop", Attributes: map[string]any{}}
		actor.Set(1061, 1)
		actor.Set(Key(2004, 8034), true)
		actor.Set(Key(13005, 101000), 100000)
		world := RocketExploreWorldInitial(RocketExploreWorldAccount(1))
		args := map[string]any{"activityId": int64(841), "mallId": row.ID, "count": int64(1)}
		if _, er := e.GenericActivityCommand(actor, 841, "buyMall", args); !IsRefusal(er) {
			t.Fatal("generic bypass", er)
		}
		for _, u := range []rocketUniverse{
			{Period: start, Frozen: false},
			{Period: start, Frozen: true},
			{Period: start - 604800, Frozen: true, Players: map[int64]*rocketExplorer{1: {ID: 1, Server: 1}}},
			{Period: start, Frozen: true, Players: map[int64]*rocketExplorer{1: {ID: 1, Server: 2}}},
		} {
			if er := writePrivate(world, "rocket-explore:v1", u); er != nil {
				t.Fatal(er)
			}
			if _, er := e.RocketCompletionShopBuy(world, actor, args); !IsRefusal(er) {
				t.Fatal("qualification bypass", er)
			}
			if Get(actor, Key(13005, 101000)) != 100000 {
				t.Fatal("refusal debited")
			}
		}
		if er := writePrivate(world, "rocket-explore:v1", rocketUniverse{Period: start, Frozen: true, Players: map[int64]*rocketExplorer{1: {ID: 1, Server: 1}}}); er != nil {
			t.Fatal(er)
		}
		nonce := fmt.Sprintf("%016x%032x", now.Unix(), row.ID)
		for i := 0; i < 2; i++ {
			if _, er := e.LimitedReceipt(actor, nonce, 1, "activity.buyMall", args, func(r *storage.Role) (any, error) { return e.RocketCompletionShopBuy(world, r, args) }); er != nil {
				t.Fatal(er)
			}
		}
		if Get(actor, Key(13005, 101000)) != 100000-row.Cost {
			t.Fatal("duplicate debit")
		}
		args["count"] = row.Limit
		if _, er := e.RocketCompletionShopBuy(world, actor, args); !IsRefusal(er) {
			t.Fatal("limit", er)
		}
		args["count"] = int64(1)
		old := now
		now = time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
		if _, er := e.RocketCompletionShopBuy(world, actor, args); !IsRefusal(er) {
			t.Fatal("manufacturing purchase", er)
		}
		now = old
	}
}
