package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestTeamWestLandCatalogActualEventSettlement(t *testing.T) {
	e := teamPveTestEngine(t)
	// Chaser appearance is a client-only table; the server intentionally does
	// not load its skeleton/portrait rows into the runtime catalog.
	chaserRaw, err := os.ReadFile("../gameconfig/data/TeamWestLandChaser.json")
	if err != nil {
		t.Fatal(err)
	}
	var chasers []gameconfig.Row
	if err = json.Unmarshal(chaserRaw, &chasers); err != nil {
		t.Fatal(err)
	}
	nativeChasers := map[int64]bool{}
	for _, row := range chasers {
		nativeChasers[row.N("tid")] = true
	}
	begin, end, _ := e.activityPeriod()
	rules := TeamWestLandTeamRules{TeamWestLandMarkRules: TeamWestLandMarkRules{begin, end}, NameLimit: 12, CreateItem: 101000, CreateCost: 10, ApplyLimit: 20, UserApplyLimit: 5, JoinCD: 60, PageSize: 10}
	seen := map[int64]bool{}
	for _, ch := range westLandCatalog.Chapters {
		native := e.Config.Get("TeamWestLandMission", ch.ID)
		if native == nil || e.Config.Get("TeamWestLandMap", native.N("map")) == nil {
			t.Fatal("missing chapter/map", ch.ID)
		}
		for _, row := range ch.Events {
			seen[row.ID] = true
		}
	}
	if len(seen) != 71 {
		t.Fatalf("unreachable event variants: %d", len(seen))
	}
	for _, cfg := range westLandCatalog.Events {
		table := "TeamWestLandEvent"
		if cfg.Type == 11 || cfg.Type == 12 {
			table = "TeamWestLandChaser"
		}
		if cfg.Type == 21 {
			table = "TeamWestLandChest"
		}
		if table == "TeamWestLandChaser" && !nativeChasers[cfg.ID] || table != "TeamWestLandChaser" && e.Config.Get(table, cfg.ID) == nil {
			t.Fatal("missing native event", cfg.ID)
		}
		for _, reward := range cfg.Rewards {
			if e.Config.Get("Item", reward.Item) == nil {
				t.Fatal("missing reward", reward.Item)
			}
		}
		actor := &storage.Role{ID: 1, Account: "catalog", Attributes: map[string]any{}}
		actor.Set(Key(2004, 8030), 1)
		world := &storage.Role{ID: 99, Account: "world"}
		p := TeamWestLandExploreState{Begin: begin, Users: map[int64]*TeamWestLandUser{1: {Account: actor.Account, Team: 1}}, Teams: map[int64]*TeamWestLandExploreTeam{}}
		team := &TeamWestLandExploreTeam{Number: 1, Leader: 1, Members: map[int64]string{1: actor.Account}, CurrentChapter: 1, Explorers: map[int64]*TeamWestLandExplorer{1: {Chapter: 1, Point: 1, Energy: 100, LastRecover: e.Sec(), Help: 10}}}
		p.Teams[1] = team
		ch, err := e.westLandGenerate(&p, team, 1)
		if err != nil {
			t.Fatal(err)
		}
		ch.Events[2] = cfg.ID
		if err = writePrivate(world, TeamWestLandWorldKey, p); err != nil {
			t.Fatal(err)
		}
		args := gameconfig.Row{"activityId": int64(867), "chapterId": int64(1), "pointId": int64(2)}
		if _, err = e.TeamWestLandExploreCommand(world, actor, rules, "explorePoint", args); err != nil {
			t.Fatal(cfg.ID, err)
		}
		if cfg.Type == 11 || cfg.Type == 12 {
			// Force a remaining hit within a persisted combat fixture; normal battle,
			// ownership and duplicate-claim checks still run in the production command.
			loaded, _ := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
			point := loaded.Teams[1].Chapters[1].Points[2]
			m := westLandMonster(point)
			m["leftHp"] = int64(1)
			writePrivate(world, TeamWestLandWorldKey, loaded)
			if _, err = e.TeamWestLandExploreCommand(world, actor, rules, "attackMonster", args); err != nil {
				t.Fatal(cfg.ID, err)
			}
			if _, err = e.TeamWestLandExploreCommand(world, actor, rules, "assistReward", args); !IsRefusal(err) {
				t.Fatal("duplicate combat reward", cfg.ID, err)
			}
		}
		for _, reward := range cfg.Rewards {
			if got := Get(actor, Key(13005, reward.Item)); got != reward.Count {
				t.Fatalf("event %d item %d got %d want %d", cfg.ID, reward.Item, got, reward.Count)
			}
		}
		raw, _ := json.Marshal(world)
		var reopened storage.Role
		json.Unmarshal(raw, &reopened)
		if _, err = e.TeamWestLandExploreCommand(&reopened, actor, rules, "explorePoint", args); !IsRefusal(err) {
			t.Fatal("reopened repeated exploration", cfg.ID, err)
		}
	}
	actor := &storage.Role{ID: 1, Account: "catalog", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8030), 1)
	detail, err := e.TeamWestLandLocalDetail(actor)
	if err != nil {
		t.Fatal(err)
	}
	if dest := os.Getenv("WEST_LAND_CATALOG_FIXTURE"); dest != "" {
		raw, _ := json.MarshalIndent(detail, "", "  ")
		if err = os.WriteFile(dest, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
