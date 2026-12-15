package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMonsterScheduleDamageRewardsAndYesterdayRank(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	// Force the configured 25,000-resource branch once; this was previously
	// rejected by the generic random-pack 10,000-item cap.
	pack := cfg.Index["AwardPack"][241043]
	copyPack := gameconfig.Row{}
	for key, value := range pack {
		copyPack[key] = value
	}
	copyPack["list"] = []any{int64(2838)}
	cfg.Index["AwardPack"][241043] = copyPack
	probe := &storage.Role{Attributes: map[string]any{}}
	if err = e.DrawPack(probe, NewAward(), 241043, 0); err != nil || Get(probe, Key(13005, 110005)) != 25000 {
		t.Fatalf("large configured reward: %v", err)
	}
	cfg.Index["AwardPack"][241043] = pack
	r := &storage.Role{ID: 10000000001, Account: "monster-test", Attributes: map[string]any{}}
	r.Set(3061, now.Unix())
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(10022, 102001), 10000000)
	r.Set(Key(11022, 102001), 100000000)
	weekday := ((now.Unix()+28800)/86400+3)%7 + 1
	var tid int64
	for _, row := range cfg.Tables["Monster"] {
		for _, day := range row.A("days") {
			if gameconfig.Number(day) == weekday {
				tid = row.N("tid")
			}
		}
	}
	if _, err = e.MonsterFight(r, tid); err == nil {
		t.Fatal("locked monster fought")
	}
	r.Set(Key(2004, 2001), 1)
	e.MonsterDaily(r)
	if Get(r, 2077) != (now.Unix()+28800)/86400+1 {
		t.Fatal("fight day differs from client secToDayIndex")
	}
	for i := int64(0); i < cfg.Constants.N("MONSTER_COUNT"); i++ {
		value, err := e.MonsterFight(r, tid)
		if err != nil {
			t.Fatal(err)
		}
		result := value.(map[string]any)["result"].(battle.Result)
		award := value.(map[string]any)["award"].(*Award)
		if result.Type != 3 || result.Damage <= 0 || len(award.IDs) == 0 {
			t.Fatal("boss damage/reward/report missing")
		}
	}
	before, _ := json.Marshal(r)
	if _, err = e.MonsterFight(r, tid); err == nil {
		t.Fatal("daily fight cap bypassed")
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("capped fight mutated state")
	}
	if _, err = e.MonsterRankAward(r, []*storage.Role{r}); err == nil {
		t.Fatal("today damage used for yesterday reward")
	}
	previous := Get(r, 3077)
	now = now.Add(24 * time.Hour)
	e.MonsterDaily(r)
	if Get(r, 1077) != 0 || Get(r, 3077) != 0 || r.State["monster:previous-damage"] != previous {
		t.Fatal("daily scores not rotated")
	}
	beforeRankReward := Get(r, Key(13005, 110240))
	value, err := e.MonsterRankAward(r, []*storage.Role{r})
	if err != nil {
		t.Fatal(err)
	}
	if len(value.(*Award).IDs) != 3 || Get(r, Key(13005, 110240)) != beforeRankReward+15 {
		t.Fatal("wrong rank rewards")
	}
	if _, err = e.MonsterRankAward(r, []*storage.Role{r}); err == nil {
		t.Fatal("duplicate rank reward accepted")
	}
	raw, _ := json.Marshal(r)
	var restored storage.Role
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.MonsterRankAward(&restored, []*storage.Role{&restored}); err == nil {
		t.Fatal("rank reward replayed after reload")
	}
	now = now.Add(48 * time.Hour)
	if _, err = e.MonsterRankAward(&restored, []*storage.Role{&restored}); err == nil {
		t.Fatal("stale previous day rewarded")
	}
}
