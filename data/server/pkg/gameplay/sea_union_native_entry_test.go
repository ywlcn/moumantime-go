package gameplay

import (
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestSeaUnionNativeFellowAcceptThenSelect(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	v, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	args := gameconfig.Row{"uuid": v.(map[string]any)["uuid"], "targetPlayerId": d.ID, "fellowType": int64(0)}
	if _, err = e.SeaUnion(w, u, c, d, "inviteGuard", args); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "acceptGuard", args); err != nil {
		t.Fatal(err)
	}
	args["slotIds"] = []int64{2, 4}
	if _, err = e.SeaUnion(w, u, c, nil, "setFellowReward", args); !IsRefusal(err) {
		t.Fatalf("captain changed accepted fellow cargo: %v", err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "setFellowReward", args); err != nil {
		t.Fatal(err)
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	if err != nil {
		t.Fatal(err)
	}
	f := fleets[55]
	if f.Guard != d.ID || len(f.FellowRewardSlotIDs) != 2 || len(f.List[1].Members) != 1 || f.List[1].Members[0] != d.ID || len(f.List[3].Members) != 1 || f.List[3].Members[0] != d.ID {
		t.Fatal("native fellow selection was not persisted")
	}
}

func TestSeaUnionNativeEntryEligibility(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	check := func(want bool) {
		t.Helper()
		v, err := e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := v.(map[string]any)["joined"].(bool)
		if !ok || got != want {
			t.Fatalf("native joined = %v, present %v, want %v", got, ok, want)
		}
	}
	check(true)
	v, err := e.SeaUnion(w, u, c, nil, "getUnionShipInfo", nil)
	if err != nil {
		t.Fatal(err)
	}
	berths := v.(map[string]any)["list"].([]*SeaUnionSlot)
	if int64(len(berths)) != 1+e.Config.Constants.N("SEA_TRADE_SUB_SHIP_NUM") {
		t.Fatalf("native empty berth count = %d", len(berths))
	}
	for i, berth := range berths {
		if berth.SlotID != int64(i+1) || len(berth.Members) != 0 || len(berth.AwardData.IDs) != 0 {
			t.Fatalf("empty berth contains cargo or members: %+v", berth)
		}
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	if err != nil {
		t.Fatal(err)
	}
	if fleets[55].Captain != 0 || len(fleets[55].List) != 0 {
		t.Fatal("display-only empty berths were persisted as a fleet")
	}
	reg, err := ReadUnions(u)
	if err != nil {
		t.Fatal(err)
	}
	g := reg.ForRole(c.ID)
	g.Level = 1
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	check(false)
	g.Level = 6
	member := g.Members[c.ID]
	member.Joined = e.Sec()
	g.Members[c.ID] = member
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	check(false)
}
