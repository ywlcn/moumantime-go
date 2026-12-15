package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"testing"
	"time"
)

func TestSeaUnionCyclePreservesUnclaimedAndDonations(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, d, nil, "apply", gameconfig.Row{"uuid": uuid, "slotId": 2, "donateCount": 3}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	old, err := e.SeaUnion(w, u, d, nil, "getUnionShipInfo", nil)
	if err != nil || old.(map[string]any)["uuid"] != uuid {
		t.Fatal("lost old cargo projection", old, err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	next := fleets[55].UUID
	if next == uuid || fleets[55].Captain != 0 {
		t.Fatal("no next cycle")
	}
	if _, err = e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal("cannot appoint next cycle", err)
	}
	if _, err = e.SeaUnion(w, u, d, nil, "getUnionReward", gameconfig.Row{"uuid": uuid, "slotId": 2}); err != nil {
		t.Fatal("archive claim", err)
	}
	current, err := e.SeaUnionLogin(w, u, d)
	if err != nil || current["uuid"] != next {
		t.Fatal("new cycle not restored after settlement", err)
	}
	before := Get(c, Key(13005, 171001))
	for i := 0; i < 2; i++ {
		if _, err = e.SeaUnion(w, u, c, nil, "getDonation", gameconfig.Row{"uuid": uuid}); err != nil {
			t.Fatal(err)
		}
	}
	if Get(c, Key(13005, 171001))-before != 3 {
		t.Fatal("archived donation lost or repeated")
	}
}

func TestSeaUnionCycleReassignKeepsPaidCargo(t *testing.T) {
	e, w, u, c, d := seaUnionFixture(t)
	out, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID})
	if err != nil {
		t.Fatal(err)
	}
	uuid := out.(map[string]any)["uuid"].(string)
	if _, err = e.SeaUnion(w, u, c, nil, "refreshUnionShip", gameconfig.Row{"uuid": uuid}); err != nil {
		t.Fatal(err)
	}
	fleets, _ := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	cargo := fleets[55].List[0].AwardData
	reg, _ := ReadUnions(u)
	g := reg.Guilds[55]
	delete(g.Members, c.ID)
	g.Leader = d.ID
	// Existing 19 true fixture members can inspect recovery, but must meet original 20 to appoint.
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	view, err := e.SeaUnion(w, u, d, nil, "getUnionShipInfo", nil)
	if err != nil || view.(map[string]any)["captain"] != int64(0) {
		t.Fatal("orphan captain projection", err)
	}
	if _, err = e.SeaUnion(w, u, d, d, "appointCaptain", gameconfig.Row{"targetPlayerId": d.ID}); !IsRefusal(err) {
		t.Fatal("member gate bypass", err)
	}
	g.Members[99] = UnionMember{ID: 99, Account: "explicit-test-fixture", Joined: e.Sec() - 172800}
	if err = writePrivate(u, "unions", reg); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaUnion(w, u, d, d, "appointCaptain", gameconfig.Row{"targetPlayerId": d.ID}); err != nil {
		t.Fatal(err)
	}
	fleets, _ = readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	if fleets[55].Captain != d.ID || fleets[55].RefreshCount != 1 || !reflect.DeepEqual(cargo, fleets[55].List[0].AwardData) {
		t.Fatal("reassignment discarded paid cargo")
	}
}
