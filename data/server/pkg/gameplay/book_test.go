package gameplay

import (
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestBookDevelopmentEffectsAndProgress(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 5900), 1)
	// Base progress is a snapshot; claiming the same counter cannot farm it.
	r.Set(Key(13005, 149100), 100)
	if err := e.BookDevelop(r, "active", 148100, 1); err != nil {
		t.Fatal(err)
	}
	for i, row := range cfg.Tables["Tech"] {
		if i >= 18 {
			break
		}
		r.Set(Key(1012, row.N("tid")), 1)
	}
	if err := e.BookProgress(r, []int64{148100, 999999}); err == nil || Get(r, Key(4163, 148100)) != 0 {
		t.Fatal("partial progress batch")
	}
	for i := 0; i < 2; i++ {
		if err := e.BookProgress(r, []int64{148100}); err != nil {
			t.Fatal(err)
		}
	}
	if Get(r, Key(4163, 148100)) != 15 {
		t.Fatal("progress cap/replay")
	}
	flat, _, err := e.giantDevelopmentBonus(r, 102013, 0)
	if err != nil || flat != 3000 {
		t.Fatal("base effect", flat, err)
	}
	flat, _, err = e.giantDevelopmentBonus(r, 102001, 0)
	if err != nil || flat != 0 {
		t.Fatal("unrelated giant affected", flat, err)
	}
	r.Set(Key(13005, 110320), 80)
	if err := e.BookDevelop(r, "levelUp", 148100, 3); err == nil || Get(r, Key(13005, 110320)) != 80 {
		t.Fatal("partial multi-level cost")
	}
	if err := e.BookDevelop(r, "levelUp", 148100, 2); err != nil || Get(r, Key(5163, 148100)) != 3 || Get(r, Key(13005, 110320)) != 0 {
		t.Fatal("multi-level upgrade", err)
	}
	if err := e.BookDevelop(r, "starUp", 148100, 1); err != nil {
		t.Fatal(err)
	}
	flat, _, err = e.giantDevelopmentBonus(r, 102001, 0)
	v, _ := e.CurveValue(4610, 1)
	if err != nil || flat != v || v <= 0 {
		t.Fatal("global star effect", flat, v, err)
	}
	if err := e.BookDevelop(r, "suitLevelUp", 1, 1); err == nil {
		t.Fatal("incomplete suit")
	}
	for _, raw := range cfg.Get("BookSuit", 1).A("books") {
		id := gameconfig.Number(raw)
		r.Set(Key(5163, id), 1)
		r.Set(Key(6163, id), 1)
	}
	if err := e.BookDevelop(r, "suitLevelUp", 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := e.BookDevelop(r, "suitLevelUp", 1, 1); err == nil {
		t.Fatal("suit advanced without stars")
	}
	team := battle.Team{Attack: 100, HP: 100, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	if err := e.companionTeam(r, &team); err != nil || len(team.Skills) != 1 || team.Skills[0].Tid != 60024 || !team.Skills[0].Passive {
		t.Fatal("suit passive missing", team, err)
	}
	if _, err := battle.Run(cfg, team, battle.Team{Attack: 1, HP: 100, Giants: []battle.Giant{{Tid: 102002, Slot: 1, Skill: 1, Level: 1}}}, 1); err != nil {
		t.Fatal("suit battle", err)
	}
	// Awakened stars require enough books of the same quality at the prior star.
	r.Set(Key(6163, 148100), 6)
	r.Set(Key(13005, 110324), 99999)
	if err := e.BookDevelop(r, "starUp", 148100, 1); err == nil {
		t.Fatal("awakening condition bypassed")
	}
	n := 0
	for _, row := range cfg.Tables["Book"] {
		id := row.N("tid")
		if cfg.Get("Item", id).N("quality") == 3 {
			r.Set(Key(5163, id), 1)
			r.Set(Key(6163, id), 6)
			n++
			if n == 5 {
				break
			}
		}
	}
	if err := e.BookDevelop(r, "starUp", 148100, 1); err != nil {
		t.Fatal("valid awakening", err)
	}
	// Every configured finish condition has an authoritative evaluator.
	for _, row := range cfg.Tables["Book"] {
		if _, err := e.bookUnits(r, row); err != nil {
			t.Fatal(row.N("tid"), err)
		}
	}
	r.Set(Key(2163, 1), 2)
	r.Set(Key(12163, 1), 9)
	r.State = map[string]int64{"book:day": (e.Sec()+28800)/86400 - 1}
	e.BookDaily(r)
	if Get(r, Key(2163, 1)) != 0 || Get(r, Key(12163, 1)) != 0 {
		t.Fatal("login/day rollover did not reset visible counters")
	}
	for _, row := range cfg.Tables["BookSuit"] {
		r.Set(Key(7163, row.N("tid")), 1)
	}
	all := battle.Team{Attack: 100, HP: 100, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	if err := e.companionTeam(r, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Skills) <= 25 {
		t.Fatal("suit skill fixture incomplete")
	}
	if _, err := battle.Run(cfg, all, battle.Team{Attack: 1, HP: 100, Giants: []battle.Giant{{Tid: 102002, Slot: 1, Skill: 1, Level: 1}}}, 1); err != nil {
		t.Fatal("all suit skills", err)
	}
}
