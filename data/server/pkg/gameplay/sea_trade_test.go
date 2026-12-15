package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeaPersonalManifestVoyageTeamsAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 123456, Account: "sea-test", Attributes: map[string]any{}}
	r.Set(5001, 29)
	r.Set(3061, now.Unix()-86400*30)
	r.Set(Key(2004, 6141), 1)
	g1, g2 := cfg.Tables["Giant"][0].N("tid"), cfg.Tables["Giant"][1].N("tid")
	r.Set(Key(1022, g1), 1)
	r.Set(Key(1022, g2), 1)
	if _, err = e.SeaPersonal(r, "getShipInfo", nil); err != nil {
		t.Fatal(err)
	}
	if err = e.SetSeaTeam(r, 5, []int64{501}, []int64{g1}); err != nil {
		t.Fatal(err)
	}
	if err = e.SetSeaTeam(r, 5, []int64{502}, []int64{g1}); err == nil {
		t.Fatal("duplicate giant")
	}
	if err = e.SetSeaTeam(r, 5, []int64{601}, []int64{g2}); err == nil {
		t.Fatal("foreign slot")
	}
	if _, err = e.SeaPersonal(r, "trade", gameconfig.Row{"slotId": 1, "teamType": 5}); err != nil {
		t.Fatal(err)
	}
	s, _ := seaState(r)
	ship := s.Ships[1]
	if ship.StartTime != now.UnixMilli() || ship.EndTime-ship.StartTime != cfg.Get("SeaTradeShip", ship.ShipID).N("time")*1000 || Get(r, 1309) != 1 {
		t.Fatal("voyage times/counter")
	}
	if err = e.SetSeaTeam(r, 5, []int64{501}, []int64{g2}); err == nil {
		t.Fatal("sailing team changed")
	}
	if err = e.SetSeaTeam(r, 6, []int64{601}, []int64{g1}); err == nil {
		t.Fatal("sailing giant reused")
	}
	if _, err = e.SeaPersonal(r, "getReward", gameconfig.Row{"slotId": 1}); err == nil {
		t.Fatal("early reward")
	}
	if _, err = e.SeaPersonal(r, "refreshShip", gameconfig.Row{"slotId": 1}); err == nil {
		t.Fatal("active voyage refreshed")
	}
	data, _ := json.Marshal(r)
	var loaded storage.Role
	if err = json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	r = &loaded
	now = time.UnixMilli(ship.EndTime)
	if _, err = e.SeaPersonal(r, "getReward", gameconfig.Row{"slotId": 1}); err != nil {
		t.Fatal(err)
	}
	for i, id := range ship.AwardData.IDs {
		if Get(r, id) != ship.AwardData.Counts[i] {
			t.Fatalf("reward %d", id)
		}
	}
	if _, err = e.SeaPersonal(r, "getReward", gameconfig.Row{"slotId": 1}); err == nil {
		t.Fatal("duplicate claim")
	}
	s, _ = seaState(r)
	if len(s.Records) != 1 || s.Ships[1].StartTime != 0 {
		t.Fatal("claim reset/history")
	}
	if _, err = e.SeaPersonal(r, "refreshShip", gameconfig.Row{"slotId": 1}); err != nil {
		t.Fatal("first free", err)
	}
	if Get(r, Key(7309, 1)) != 0 {
		t.Fatal("free refresh did not decrement")
	}
	r.Set(Key(13005, 171001), 2)
	if _, err = e.SeaPersonal(r, "refreshShip", gameconfig.Row{"slotId": 1}); err != nil {
		t.Fatal("paid refresh", err)
	}
	if Get(r, Key(13005, 171001)) != 1 {
		t.Fatal("refresh cost")
	}
	now = now.Add(24 * time.Hour)
	e.SeaDaily(r)
	if Get(r, 1309) != 0 || Get(r, Key(7309, 1)) != cfg.Constants.N("SEA_TRADE_PER_FREE_REFRESH") {
		t.Fatal("daily reset")
	}
	delete(state(r), "sea:refresh-remaining:v1")
	r.Set(Key(7309, 1), 2)
	r.Set(Key(7309, 2), 0)
	e.SeaDaily(r)
	e.SeaDaily(r)
	if Get(r, Key(7309, 1)) != 0 || Get(r, Key(7309, 2)) != 1 {
		t.Fatal("legacy refresh migration repeated or minted free count")
	}
	// Validate every personal ship's configured manifest, including bonus pools.
	original := cfg.Tables["SeaTradeShipReward"]
	for _, row := range original {
		if row.N("ship") < 1 || row.N("ship") > 5 {
			continue
		}
		cfg.Tables["SeaTradeShipReward"] = []gameconfig.Row{row}
		for i := 0; i < 12; i++ {
			manifest, er := e.newSeaShip(r, 1)
			if er != nil {
				t.Fatal(row.N("tid"), er)
			}
			for j, id := range manifest.AwardData.IDs {
				if cfg.Get("Item", id/100000) == nil || manifest.AwardData.Counts[j] <= 0 {
					t.Fatal("invalid manifest item")
				}
			}
		}
	}
	cfg.Tables["SeaTradeShipReward"] = original
}
