package gameplay

import (
	"shiguang/pkg/gameconfig"
	"testing"
)

// Assert both the UI ship identity and its original configuration reward family.
func TestSeaFleetOriginalShipFamilies(t *testing.T) {
	e, w, u, c, _ := seaUnionFixture(t)
	c.Set(Key(2004, 6143), 1)
	c.Set(Key(13005, 171002), 1)
	c.Set(Key(13005, 171001), 1000)
	if _, err := e.SeaUnion(w, u, c, c, "appointCaptain", gameconfig.Row{"targetPlayerId": c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SeaGold(w, u, c, "goGoldFleet"); err != nil {
		t.Fatal(err)
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](w, seaUnionKey)
	if err != nil {
		t.Fatal(err)
	}
	check := func(f *SeaUnionFleet, id, kind int64) {
		t.Helper()
		for _, slot := range f.List {
			row := e.Config.Get("SeaTradeShipReward", slot.ShipRewardID)
			wantKind := kind
			if slot.SlotID != 1 {
				wantKind++
			}
			if slot.ShipID != id || row.N("ship") != id || row.N("type") != wantKind || (row.N("shipSlot") != 0 && row.N("shipSlot") != slot.SlotID) {
				t.Fatalf("ship=%d slot=%d reward=%v wanted family %d/%d", slot.ShipID, slot.SlotID, row, id, wantKind)
			}
		}
	}
	normal := fleets[55]
	var gold *SeaUnionFleet
	for _, f := range fleets {
		if f.GoldFleet {
			gold = f
		}
	}
	if gold == nil {
		t.Fatal("no gold fleet")
	}
	check(normal, 7, 1)
	check(gold, 6, 3)
	threshold := e.Config.Constants.N("SEA_TRADE_UNION_SHIP_EVOLVE_REFRESH")
	for n := int64(1); n <= threshold+1; n++ {
		if err = e.seaUnionRefresh(c, normal, "refreshUnionShip"); err != nil {
			t.Fatal(err)
		}
		if err = e.seaUnionRefresh(c, gold, "refreshUnionShip"); err != nil {
			t.Fatal(err)
		}
		if n < threshold {
			check(normal, 7, 1)
		} else {
			check(normal, 8, 5)
		}
		check(gold, 6, 3)
	}
}
