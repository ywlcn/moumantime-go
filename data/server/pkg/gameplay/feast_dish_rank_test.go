package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestFeastDishRankUsesHostedCounts(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1800000000, 0) }
	r := &storage.Role{ID: 123, Account: "dish-rank-owner", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 8013), 1)
	p, err := e.activityProgress(r, FeastActivityID)
	if err != nil {
		t.Fatal(err)
	}
	p.Joined = true
	if err = saveActivityProgress(r, FeastActivityID, p); err != nil {
		t.Fatal(err)
	}
	banquets := e.Config.Tables["FeastOpen"]
	if len(banquets) == 0 {
		t.Fatal("missing native banquet config")
	}
	b := banquets[0]
	r.Set(Key(12316, b.N("tid")), 3)
	out, err := e.ActivityRankList(r, []*storage.Role{r}, FeastActivityID, 2203, 262)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		RankMsgList []struct {
			Type       int64
			RankInfo   []ActivityRankListRow
			MyRank     int64
			MyValue    string
			TotalScore int64
		}
	}
	if err = json.Unmarshal([]byte(out.RankMsg.RankList), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.RankMsgList) != len(e.Config.Tables["FeastDishType"]) {
		t.Fatal("missing dish categories")
	}
	found := false
	for _, group := range parsed.RankMsgList {
		if group.Type == b.N("type") {
			found = true
			if group.TotalScore != 3*b.N("score") || group.MyRank != 1 || len(group.RankInfo) != 1 || group.RankInfo[0].PlayerID != r.ID {
				t.Fatalf("hosted score mismatch: %+v", group)
			}
		} else if group.TotalScore != 0 || len(group.RankInfo) != 0 || group.MyRank != 0 {
			t.Fatal("unearned dish score")
		}
	}
	if !found {
		t.Fatal("banquet category absent")
	}
}
