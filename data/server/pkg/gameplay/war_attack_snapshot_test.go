package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestWarAttackSnapshotDurableCity(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "snapshot-test", Attributes: map[string]any{}}
	w := &storage.Role{ID: 9, Account: "snapshot-world", Attributes: map[string]any{}}
	r.Set(Key(2004, 5006), true)
	r.Set(71041, 1)
	r.Set(63041, 1)
	u := &UnionRegistry{Guilds: map[int64]*UnionData{1: {ID: 1, Level: 5, Leader: 1, Members: map[int64]UnionMember{}}}}
	roles := map[string]*storage.Role{r.Account: r, w.Account: w}
	for i := int64(1); i <= 5; i++ {
		u.Guilds[1].Members[i] = UnionMember{ID: i, Account: r.Account}
	}
	if err = writePrivate(w, "unions", u); err != nil {
		t.Fatal(err)
	}
	var city int64
	for _, c := range cfg.Tables["WarCity"] {
		if c.N("map") == 1 && len(c.A("npc_list")) > 0 {
			city = c.N("tid")
			break
		}
	}
	if city == 0 {
		t.Fatal("no city")
	}
	// Query fixture only: actual persisted depleted city, not a generated victory.
	if err = writePrivate(w, "war:territory", &WarTerritory{Cities: map[int64]*WarCityBattle{city: {City: city, Round: 1, NPC: map[int64]int64{}}}}); err != nil {
		t.Fatal(err)
	}
	// Members must resolve to their real role identity.
	for i := int64(2); i <= 5; i++ {
		acc := string(rune('a' + i))
		p := &storage.Role{ID: i, Account: acc, Attributes: map[string]any{}}
		roles[acc] = p
		u.Guilds[1].Members[i] = UnionMember{ID: i, Account: acc}
	}
	if err = writePrivate(w, "unions", u); err != nil {
		t.Fatal(err)
	}
	v, err := e.WarAttackSnapshot(w, r, roles, []int64{city})
	if err != nil {
		t.Fatal(err)
	}
	row := v.([]any)[0].(map[string]any)
	if len(row["npcList"].([]any)) != 0 || row["npcMax"].(int64) <= 0 || row["tid"] != city {
		t.Fatalf("bad durable snapshot: %#v", row)
	}
	if _, err = e.WarAttackSnapshot(w, r, roles, []int64{city, city}); !IsRefusal(err) {
		t.Fatal("duplicate accepted")
	}
	if _, err = e.WarAttackSnapshot(w, r, roles, []int64{999999999}); !IsRefusal(err) {
		t.Fatal("unknown city accepted")
	}
	r.Set(Key(2004, 5006), false)
	if _, err = e.WarAttackSnapshot(w, r, roles, []int64{city}); !IsRefusal(err) {
		t.Fatal("locked query accepted")
	}
	if dest := os.Getenv("FAST_A_SNAPSHOT"); dest != "" {
		b, _ := json.Marshal(v)
		if err = os.WriteFile(dest, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
