package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionWallConstructionPersistenceAndEffects(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "builder", Attributes: map[string]any{}}
	s := &storage.Role{ID: 2, Account: "shared", Attributes: map[string]any{}}
	r.Set(Key(2004, 116), 1)
	r.Set(Key(13005, 110097), 30)
	r.Set(Key(13005, 101000), 10000)
	g := &UnionData{ID: 1000001, Level: 1, Leader: 1, Members: map[int64]UnionMember{1: {ID: 1, Account: r.Account, Job: 1}}}
	e.projectUnion(r, g)
	if err = writePrivate(s, "unions", &UnionRegistry{NextID: g.ID, Guilds: map[int64]*UnionData{g.ID: g}}); err != nil {
		t.Fatal(err)
	}
	roles := map[string]*storage.Role{r.Account: r, s.Account: s}
	build := func(item, batch bool) error {
		_, err := e.UnionCommand(s, roles, r, "buildGreatWall", map[string]any{"useItem": item, "batch": batch})
		return err
	}
	if build(true, true) == nil {
		t.Fatal("locked batch accepted")
	}
	for i := 0; i < 10; i++ {
		if err = build(true, false); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 21052) != 10 || Get(r, 34051) != 1 || Get(r, Key(13005, 110097)) != 20 || Get(r, Key(13005, 110171)) != 20 || Get(r, 3051) != 1000 {
		t.Fatalf("wall counters %v", r.Attributes)
	}
	var productionBonus int64
	if err = e.wallEffects(r, func(effect, arg, value int64) error {
		if effect == 3005 {
			productionBonus += value
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if productionBonus != 20 {
		t.Fatalf("first gate production bonus %d", productionBonus)
	}
	if err = build(true, true); err != nil {
		t.Fatal(err)
	}
	if Get(r, 21052) != 15 || Get(r, Key(13005, 110097)) != 15 {
		t.Fatal("batch didn't build five")
	}
	for i := 0; i < 10; i++ {
		if err = build(false, false); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, 20051) != 10 || Get(r, Key(13005, 101000)) != 5475 {
		t.Fatalf("diamond cost/reward %d", Get(r, Key(13005, 101000)))
	}
	before, _ := json.Marshal(r)
	if build(false, false) == nil {
		t.Fatal("daily cap bypass")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("refused capped build changed role")
	}
	bytes, _ := json.Marshal(s)
	var reloaded storage.Role
	if err = json.Unmarshal(bytes, &reloaded); err != nil {
		t.Fatal(err)
	}
	rank, err := e.UnionQuery(&reloaded, r, "getGreatWallBuildRank", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rank.([]map[string]any)[0]["mile"] != int64(25) {
		t.Fatal("rank lost after reload")
	}
	records, err := e.UnionQuery(&reloaded, r, "getGreatWallBuildRoles", nil)
	if err != nil || len(records.([]int64)) != 25 {
		t.Fatal("wall build records missing")
	}
	now = now.Add(24 * time.Hour)
	if err = build(false, false); err != nil {
		t.Fatal(err)
	}
	if Get(r, 20051) != 1 {
		t.Fatal("daily count did not reset")
	}
	e.projectUnion(r, nil)
	productionBonus = 0
	_ = e.wallEffects(r, func(effect, arg, value int64) error { productionBonus += value; return nil })
	if Get(r, 21052) != 0 || productionBonus != 0 {
		t.Fatal("departed member retained wall bonus")
	}
}
