package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestExpandedTaskCatalogNativePayload(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 81200, Account: "expanded", Attributes: map[string]any{}}
	for _, k := range []int64{975, 5150, 8022, 8012, 6151} {
		r.Set(Key(2004, k), 1)
	}
	r.Set(1061, 1)
	output := map[int64]any{}
	for id, count := range map[int64]int{809: 20, 814: 43, 816: 43, 817: 37, 818: 36, 847: 22, 868: 59} {
		d, err := e.ActivityDetail(r, id)
		if err != nil {
			t.Fatal(id, err)
		}
		configs := d.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["conditionConfig"].([]any)
		if len(configs) != count {
			t.Fatalf("%d conditions %d want %d", id, len(configs), count)
		}
		output[id] = d
	}
	// Realm targets must name real native states, not merely look sequential.
	for _, g := range expandedTasks {
		if g.Source == "realm" {
			for _, target := range g.Targets {
				if e.joyCivilRow("JoylifeState", func() int64 {
					if g.Activity == 814 {
						return 220
					}
					return JoyLifeCivilizationKind(g.Activity)
				}(), target) == nil {
					t.Fatal("invalid native realm", g.Activity, target)
				}
			}
		}
	}
	if path := os.Getenv("EXPANDED_TASK_FIXTURE"); path != "" {
		b, err := json.MarshalIndent(output, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExpandedTaskTransportPersistReset(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	makeRole := func() *storage.Role {
		r := &storage.Role{ID: 9001, Account: "expanded-transport", Attributes: map[string]any{}}
		r.Set(Key(2004, 8012), 1)
		r.Set(Key(13005, 171301), 100)
		return r
	}
	tx := func(fn func(*storage.Role) error) {
		t.Helper()
		if _, err := store.Transaction("expanded-transport", makeRole, fn); err != nil {
			t.Fatal(err)
		}
	}
	tx(func(r *storage.Role) error {
		if _, err := e.Transport(r, "draw", 1, 1, false, nil); err != nil {
			return err
		}
		transport, _ := e.transportState(r)
		gifts := map[int64]int64{}
		for item, count := range transport.Goods {
			gifts[item] = count
		}
		if _, err := e.Transport(r, "giveGift", 0, 0, false, gifts); err != nil {
			return err
		}
		if _, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47101}); err != nil {
			return err
		}
		before := Get(r, Key(13005, 101000))
		if _, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47001, 47002}); !IsRefusal(err) {
			t.Fatal("partial batch accepted", err)
		}
		if Get(r, Key(13005, 101000)) != before {
			t.Fatal("partial award escaped")
		}
		_, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47001})
		return err
	})
	store.Close()
	store, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tx(func(r *storage.Role) error {
		if _, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47001}); !IsRefusal(err) {
			t.Fatal("duplicate after restart", err)
		}
		st, err := e.transportState(r)
		if err != nil || st.TaskDailyDraws != 1 {
			t.Fatal(st, err)
		}
		return nil
	})
	now = now.Add(24 * time.Hour)
	tx(func(r *storage.Role) error {
		if _, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47001}); !IsRefusal(err) {
			t.Fatal("yesterday progress reused")
		}
		if _, err := e.Transport(r, "draw", 1, 1, false, nil); err != nil {
			return err
		}
		_, err := e.ExpandedActivityTaskClaim(nil, r, 847, []int64{47001})
		return err
	})
}

func TestExpandedTaskPetDailyFromParticipation(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	r := &storage.Role{ID: 9004, Account: "expanded-pet", Attributes: map[string]any{}, State: map[string]int64{}}
	r.Set(Key(2004, 975), 1)
	r.Set(1061, 1)
	w := &storage.Role{ID: 9999, Account: "expanded-pet-world", Attributes: map[string]any{}}
	pet := e.Config.Tables["Pet"][0].N("tid")
	r.Set(Key(1071, pet), 1)
	r.Set(Key(3071, pet), 1)
	e.PetFightDaily(r)
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 809, []int64{41201}); !IsRefusal(err) {
		t.Fatal("empty daily progress")
	}
	if _, err := e.PetFightCommand(w, r, 809, "addPet", pet); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 809, []int64{41201}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 809, []int64{41101}); !IsRefusal(err) {
		t.Fatal("participation fabricated settled score")
	}
	now = now.Add(24 * time.Hour)
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 809, []int64{41201}); !IsRefusal(err) {
		t.Fatal("old pet participation reused")
	}
}

func TestExpandedTaskJoyBoxesAndWeeklyReset(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	period, _, _ := e.activityPeriod()
	r := &storage.Role{ID: 9002, Account: "expanded-joy", Attributes: map[string]any{}}
	r.Set(Key(2004, 5150), 1)
	r.Set(1061, 1)
	for _, id := range []int64{816, 817} {
		if _, err := e.JoyLifeCivilizationCommand(r, "getUserDataForEnterActivity", id); err != nil {
			t.Fatal(err)
		}
		p, err := readPrivate[*JoyLifeCivilization](r, joyCivilKey(id))
		if err != nil {
			t.Fatal(err)
		}
		if p.Missions == nil {
			p.Missions = map[int64]*JoyLifeMission{}
		}
		p.Missions[1] = &JoyLifeMission{MissionID: 1, Grids: []*JoyLifeGrid{{X: 1, Y: 1, FinishStatus: 2}, {X: 1, Y: 1, FinishStatus: 2}}}
		if err = writePrivate(r, joyCivilKey(id), p); err != nil {
			t.Fatal(err)
		}
		if _, err = e.ExpandedActivityTaskClaim(nil, r, id, []int64{30301}); !IsRefusal(err) {
			t.Fatal("unearned box")
		}
		if _, err = e.ExpandedActivityTaskClaim(nil, r, id, []int64{30402}); !IsRefusal(err) {
			t.Fatal("duplicate grid inflated progress")
		}
		if _, err = e.ExpandedActivityTaskClaim(nil, r, id, []int64{30401}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.ExpandedActivityTaskClaim(nil, r, id, []int64{30301}); err != nil {
			t.Fatal(err)
		}
	}
	now = time.Unix(period+7*86400+3600, 0)
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 817, []int64{30401}); !IsRefusal(err) {
		t.Fatal("previous week grid reused")
	}
}

func TestExpandedTaskAllianceAuthority(t *testing.T) {
	e := ployTestEngine(t)
	now := time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	period, _, _ := e.activityPeriod()
	r := &storage.Role{ID: 9003, Account: "expanded-chaos", Attributes: map[string]any{}}
	r.Set(Key(2004, 8022), 1)
	w := &storage.Role{ID: 9999, Account: "expanded-world", Attributes: map[string]any{}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(writePrivate(w, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{10: {ID: 10, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}}}))
	must(writePrivate(w, chaosJourneyCityKey, &ChaosJourneyCityBook{Period: period, Guilds: map[int64]*ChaosJourneyCityGuild{10: {ID: 10, Members: map[int64]string{r.ID: r.Account}}}}))
	must(writePrivate(w, chaosCityBattleKey, &ChaosCityBattleBook{Period: period, Contributions: map[int64]map[int64]int64{10: {r.ID: 1000}, 20: {999: 1000000}}}))
	if _, err := e.ExpandedActivityTaskClaim(nil, r, 818, []int64{58201}); !IsRefusal(err) {
		t.Fatal("worldless alliance claim")
	}
	if _, err := e.ExpandedActivityTaskClaim(w, r, 818, []int64{58202}); !IsRefusal(err) {
		t.Fatal("foreign guild count leaked")
	}
	_, err := e.ExpandedActivityTaskClaim(w, r, 818, []int64{58201})
	must(err)
	r.Account = "different"
	if _, err = e.ExpandedActivityTaskClaim(w, r, 818, []int64{58202}); !IsRefusal(err) {
		t.Fatal("membership identity not checked")
	}
}
