package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeasonRank2691TrueScoreSettlement(t *testing.T) {
	e := ployTestEngine(t)
	start, end, _ := e.activityPeriod()
	now := time.Unix(start+86400, 0)
	e.Now = func() time.Time { return now }
	actor := &storage.Role{ID: 1, Account: "season-rank", Attributes: map[string]any{}}
	actor.Set(Key(2004, 8021), 1)
	actor.Set(1061, 1)
	actor.Set(5001, 25)
	if err := e.GenericActivityObserve(actor); err != nil {
		t.Fatal(err)
	}
	p, err := e.activityProgress(actor, 858)
	if err != nil {
		t.Fatal(err)
	}
	total := int64(0)
	for _, row := range e.Config.Tables["SeasonActivityScore"] {
		if row.N("season") == 1 {
			total += Get(actor, Key(3325, row.N("tid")))
		}
	}
	if total <= 0 || p.Score != total || p.Score == 25 {
		t.Fatal("rank must use season score, not level", p.Score, total)
	}
	detail, err := e.GenericActivityDetail(actor, 858)
	if err != nil {
		t.Fatal(err)
	}
	cfg := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
	if len(cfg["rankConfig"].([]any)) != 6 {
		t.Fatal("season reward tiers missing")
	}
	args := map[string]any{"activityId": int64(858), "rankTid": int64(2691)}
	out, err := e.GenericActivityQuery(actor, nil, 858, "getRank", args)
	if err != nil || out.(*RankResult).MyRank != 1 || out.(*RankResult).MyValue != total {
		t.Fatal(out, err)
	}
	if _, err = e.GenericActivityQuery(actor, nil, 858, "getRankReward", args); !IsRefusal(err) {
		t.Fatal("early season award", err)
	}
	now = time.Unix(end+1, 0)
	actor.Set(5001, 200)
	if err = e.GenericActivityObserve(actor); err != nil {
		t.Fatal(err)
	}
	p, err = e.activityProgress(actor, 858)
	if err != nil || p.Score != total {
		t.Fatal("settlement score changed", err)
	}
	before := Get(actor, Key(13005, 101000))
	if _, err = e.GenericActivityQuery(actor, nil, 858, "getRankReward", args); err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) <= before {
		t.Fatal("no award")
	}
	raw, _ := json.Marshal(actor)
	restored := &storage.Role{}
	if err = json.Unmarshal(raw, restored); err != nil {
		t.Fatal(err)
	}
	if _, err = e.GenericActivityQuery(restored, nil, 858, "getRankReward", args); !IsRefusal(err) {
		t.Fatal("season replay award", err)
	}
	outsider := &storage.Role{ID: 99, Account: "unplayed", Attributes: map[string]any{}}
	outsider.Set(Key(2004, 8021), 1)
	outsider.Set(1061, 1)
	if _, err = e.GenericActivityQuery(outsider, []*storage.Role{actor}, 858, "getRankReward", args); !IsRefusal(err) {
		t.Fatal("display robot or nonparticipant award", err)
	}
	if path := os.Getenv("SEASON_RANK_WIRE"); path != "" {
		state, _ := e.GenericActivityQuery(actor, nil, 858, "rankState", map[string]any{"rankType": int64(2691)})
		raw, _ := json.Marshal(map[string]any{"detail": detail, "rank": out, "state": state})
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJoyLifeRankNativeTabsAndRewards(t *testing.T) {
	e := ployTestEngine(t)
	start, end, _ := e.activityPeriod()
	now := time.Unix(start+3*86400, 0)
	e.Now = func() time.Time { return now }
	actor := &storage.Role{ID: 7, Account: "joy-real-rank", Attributes: map[string]any{}}
	actor.Set(Key(2004, 5150), 1)
	actor.Set(1061, 1)
	p, err := e.joyLifePractice(actor)
	if err != nil {
		t.Fatal(err)
	}
	p.SectID = 2
	if err = writePrivate(actor, joyLifeStateKey, p); err != nil {
		t.Fatal(err)
	}
	world := &storage.Role{ID: 99, Account: "world", Attributes: map[string]any{}}
	book := &JoyLifePVPBook{Period: start, Rounds: map[int64]*JoyLifePVPRound{1: {Ended: true, Eligible: map[int64]bool{7: true}, Members: map[int64]*JoyLifePVPParticipant{7: {ID: 7, Camp: 2, SeizeScore: 100}}, CampScore: map[int64]int64{2: 200}}}}
	if err = writePrivate(world, joyPVPKey(1), book); err != nil {
		t.Fatal(err)
	}
	wire := map[string]any{"config": JoyLifeRankConfigs()}
	for _, kind := range []int64{1201, 1204, 1205} {
		out, er := e.JoyLifeRankCommand(world, actor, nil, kind, 100, "getRank")
		if er != nil || out.(*RankResult).MyRank != 1 {
			t.Fatal(kind, out, er)
		}
		wire[fmt.Sprint("rank", kind)] = out
		if _, er = e.JoyLifeRankCommand(world, actor, nil, kind, 100, "getRankReward"); !IsRefusal(er) {
			t.Fatal("early reward", er)
		}
	}
	personal, err := e.JoyLifeRankCommand(world, actor, nil, 1204, 100, "getRank")
	if err != nil {
		t.Fatal(err)
	}
	wire["personal"] = personal
	teams, err := e.JoyLifeRankCommand(world, actor, nil, 1205, 100, "list")
	if err != nil {
		t.Fatal(err)
	}
	wire["teams"] = teams
	var payload map[string]any
	if err = json.Unmarshal([]byte(teams.(*ActivityRankListResult).RankMsg.RankList), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload["teamEntityList"].([]any)) != 1 {
		t.Fatal("native team field")
	}
	now = time.Unix(end+1, 0)
	for _, kind := range []int64{1201, 1204, 1205} {
		if _, err = e.JoyLifeRankCommand(world, actor, nil, kind, 100, "getCommonRankReward"); err != nil {
			t.Fatal(kind, err)
		}
	}
	raw, _ := json.Marshal(actor)
	restored := &storage.Role{}
	if err = json.Unmarshal(raw, restored); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int64{1201, 1204, 1205} {
		if _, err = e.JoyLifeRankCommand(world, restored, nil, kind, 100, "getRankReward"); !IsRefusal(err) {
			t.Fatal("duplicate restart reward", kind, err)
		}
	}
	outsider := &storage.Role{ID: 8, Account: "not-qualified", Attributes: map[string]any{}}
	outsider.Set(Key(2004, 5150), 1)
	outsider.Set(1061, 1)
	copyP := *p
	copyP.SectID = 2
	if err = writePrivate(outsider, joyLifeStateKey, &copyP); err != nil {
		t.Fatal(err)
	}
	if _, err = e.JoyLifeRankCommand(world, outsider, nil, 1205, 100, "getRankReward"); !IsRefusal(err) {
		t.Fatal("unqualified camp award", err)
	}
	if path := os.Getenv("JOYLIFE_RANK_WIRE"); path != "" {
		raw, _ := json.Marshal(wire)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
