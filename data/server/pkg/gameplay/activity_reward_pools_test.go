package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestActivityRewardPoolsConfiguredItemsAndChoiceSettlement(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 26, 5, 0, 0, 0, time.UTC) }}
	role := func(unlock int64) *storage.Role {
		r := &storage.Role{ID: 42, Account: "pool-test", Attributes: map[string]any{}}
		r.Set(Key(2004, unlock), 1)
		return r
	}
	for name, rows := range activityRewardPools {
		for _, row := range rows {
			for _, p := range row.Rewards {
				r := role(0)
				if err = e.Grant(r, NewAward(), p.Item, p.Count); err != nil {
					t.Fatalf("%s prize %d: %v", name, p.Item, err)
				}
			}
		}
	}
	{
		r := role(8023)
		r.Set(Key(13005, 101000), 10000)
		if _, err = e.LotteryWheel(r, "setWish", map[string]int64{"wishIndex": 6}); err != nil {
			t.Fatal(err)
		}
		for batch := 0; batch < 10; batch++ {
			out, er := e.LotteryWheel(r, "draw", map[string]int64{"times": 10, "drawItemType": 0})
			if er != nil {
				t.Fatal(er)
			}
			reply := out.(map[string]any)
			ids := reply["list"].([]int64)
			award := reply["award"].(*Award)
			if len(ids) != 10 || len(award.IDs) != 10 {
				t.Fatal("lottery result length")
			}
			for i, id := range ids {
				choice := int64(0)
				if id == 1 {
					choice = 5
				}
				p := activityRewardPools["wheel"][id-1].Rewards[choice]
				if award.IDs[i] != Key(13005, p.Item) || award.Counts[i] != p.Count {
					t.Fatal("lottery draw differs from published pool", id)
				}
			}
		}
	}
	// Each appended rare choice is accepted, encoded in the native table, and
	// granted by a real draw reaching the persisted tenth-draw guarantee.
	for i, row := range activityRewardPools["lion.rare"] {
		r := role(3005)
		r.Set(Key(13005, 101000), 1)
		s, er := e.lionState(r)
		if er != nil {
			t.Fatal(er)
		}
		s.First = true
		s.Count = 9
		s.Luck = 9
		s.Choice = int64(i)
		s.Last = int64(i)
		if er = e.saveLion(r, s); er != nil {
			t.Fatal(er)
		}
		w := &storage.Role{ID: 99, Account: "pool-world", Attributes: map[string]any{}}
		if _, er = e.LionTreasure(w, r, "draw", 1, false); er != nil {
			t.Fatal(i, er)
		}
		p := row.Rewards[0]
		if Get(r, Key(13005, p.Item)) != p.Count {
			t.Fatal("lion settlement differs from pool", i)
		}
		detail, er := e.GenericActivityDetail(r, 844)
		if er != nil {
			t.Fatal(er)
		}
		params := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["paramConfig"].([]any)
		found := false
		for _, raw := range params {
			x := raw.(map[string]any)
			if x["param"] == "LIONTREASURE_DRAW_RARE_POOL" {
				found = strings.Contains(x["value"].(string), fmt.Sprintf("%d=%d;100", p.Item, p.Count))
			}
		}
		if !found {
			t.Fatal("rare award missing from client config")
		}
	}
	// Finishing valid near-complete isolated boards tests the appended sixth
	// option while preserving the original board and progression rules.
	{
		r := role(5052)
		s, _ := e.huntingState(r)
		s.Custom[1] = 5
		s.Eyes = map[int64]int64{0: 1000, 35: 1003}
		for i := int64(0); i < 36; i++ {
			if !huntingBig(i) {
				s.Indexed = append(s.Indexed, i)
			}
		}
		if err = e.saveHunting(r, s); err != nil {
			t.Fatal(err)
		}
		if _, err = e.TreasureHunting(r, "pass", nil); err != nil {
			t.Fatal(err)
		}
		p, _ := activityPoolPrize("hunting.big", 5)
		if Get(r, Key(13005, p.Item)) != p.Count {
			t.Fatal("hunting choice not granted")
		}
	}
	{
		r := role(8035)
		r.Set(Key(13005, 101000), 1)
		s, _ := e.rabbitState(r)
		s.Left = []int64{14}
		s.Choices[1] = 5
		if err = e.saveRabbit(r, s); err != nil {
			t.Fatal(err)
		}
		if _, err = e.FairyRabbit(r, "draw", nil); err != nil {
			t.Fatal(err)
		}
		p, _ := activityPoolPrize("rabbit.big", 5)
		if Get(r, Key(13005, p.Item)) != p.Count {
			t.Fatal("rabbit choice not granted")
		}
	}
	{
		r := role(5151)
		r.Set(Key(13005, 101000), 9)
		if _, err = e.Kyoto(r, "chooseReward", 1, 0, "101=6#102=6#103=6"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 9; i++ {
			if _, err = e.Kyoto(r, "shoot", 1, 1, ""); err != nil {
				t.Fatal(err)
			}
		}
		p, _ := activityPoolPrize("kyoto.choice", 5)
		if Get(r, Key(13005, p.Item)) != p.Count*3 {
			t.Fatal("kyoto choice not granted")
		}
	}
	{
		r := role(5022)
		r.Set(Key(13005, 135003), 1)
		if _, err = e.MusterArmy(r, "drawoptional", nil, map[int64]int64{1: 5}); err != nil {
			t.Fatal(err)
		}
		if _, err = e.MusterArmy(r, "draw", map[string]int64{"count": 1}, nil); err != nil {
			t.Fatal(err)
		}
		p, _ := activityPoolPrize("muster.choice", 5)
		if Get(r, Key(13005, p.Item)) != p.Count {
			t.Fatal("muster choice not granted")
		}
	}
	for _, id := range []int64{843, 844, 845, 846, 848, 849} {
		var unlock int64
		for _, d := range genericActivityDefinitions() {
			if d.ID == id {
				unlock = d.Unlock
			}
		}
		r := role(unlock)
		v, er := e.GenericActivityDetail(r, id)
		if er != nil {
			t.Fatal(id, er)
		}
		var unique map[string]any
		if er = json.Unmarshal([]byte(v.(map[string]any)["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &unique); er != nil {
			t.Fatal(id, er)
		}
		switch id {
		case 843:
			if unique["draws"].([]any)[0].(map[string]any)["reward"] != activityPoolString("muster.choice", ";") {
				t.Fatal("muster client choices mismatch")
			}
		case 845:
			if !strings.Contains(unique["monsterConfig"].([]any)[0].(map[string]any)["award"].(string), "6#110066=50") {
				t.Fatal("kyoto sixth choice missing")
			}
		case 846:
			if unique["stage"].([]any)[0].(map[string]any)["rewards"] != activityPoolString("rabbit.big", ";") {
				t.Fatal("rabbit client choices mismatch")
			}
		case 848:
			if unique["stage"].([]any)[0].(map[string]any)["customRewards"] != activityPoolString("hunting.big", "|") {
				t.Fatal("hunting client choices mismatch")
			}
		case 849:
			if unique["t_s_activity_lottery_wheel"].([]any)[0].(map[string]any)["rewards"] != activityPrizeString(activityRewardPools["wheel"][0].Rewards, "|") {
				t.Fatal("wheel client choices mismatch")
			}
		}
	}
}
