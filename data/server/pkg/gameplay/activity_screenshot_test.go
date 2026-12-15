package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLionGiftsPurchaseAndReload(t *testing.T) {
	e := ployTestEngine(t)
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	account := fmt.Sprintf("lion-gifts-%d", time.Now().UnixNano())
	_, err = s.Transaction(account, func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }, func(r *storage.Role) error {
		r.Set(300502004, 1)
		r.Set(Key(13005, 100000), 1000000)
		detail, er := e.GenericActivityDetail(r, 844)
		if er != nil {
			return er
		}
		rows := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mallConfig"].([]any)
		gifts := 0
		original := map[int64]bool{1: false, 3: false, 4: false, 5: false}
		for _, raw := range rows {
			row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
			if row["shopType"] == int64(203) {
				gifts++
				if _, ok := original[row["id"].(int64)]; ok {
					original[row["id"].(int64)] = true
				}
			}
		}
		if gifts < 4 {
			return fmt.Errorf("gift tab has %d offers", gifts)
		}
		for id, found := range original {
			if !found {
				return fmt.Errorf("original gift %d missing from native gift tab", id)
			}
		}
		for _, id := range []int64{1, 3, 4, 5} {
			if _, er = e.GenericActivityCommand(r, 844, "buyMall", map[string]any{"mallId": id, "count": int64(1)}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.LoadOrCreate(account, nil)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 100000)) != 250000 || Get(r, Key(13005, 101000)) != 85 {
		t.Fatal("gift balances lost on reload")
	}
	_, err = s.Transaction(account, func() *storage.Role { return &storage.Role{Account: account, Attributes: map[string]any{}} }, func(r *storage.Role) error {
		_, er := e.GenericActivityCommand(r, 844, "buyMall", map[string]any{"mallId": int64(1), "count": int64(1)})
		return er
	})
	if err == nil {
		t.Fatal("free gift repeat accepted after reload")
	}
	r, err = s.LoadOrCreate(account, nil)
	if err != nil || Get(r, Key(13005, 101000)) != 85 {
		t.Fatal("rejected purchase changed rewards")
	}
}

func TestScreenshotActivityRanksAndSnakeFunds(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1800000000, 0) }
	period, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(period+100, 0) }
	r := &storage.Role{ID: 1, Account: "screenshot-rank", Attributes: map[string]any{}}
	for k, v := range map[int64]int64{1061: 1, 1052: 7, 801302004: 1, 206602004: 1, 520402004: 1} {
		r.Set(k, v)
	}
	world := &storage.Role{Attributes: map[string]any{}}
	for _, typ := range []int64{1, 2} {
		out, err := e.FourSeaRankDisplay(world, r, typ)
		if err != nil {
			t.Fatal(err)
		}
		var display struct{ RankInfo []any }
		if json.Unmarshal([]byte(out.RankMsg.RankList), &display) != nil || len(display.RankInfo) != 30 || out.RankMsg.MyRank != 0 {
			t.Fatal("display-only rows must not rank the actor")
		}
	}
	teams := FourSeaTeamState{Begin: period, Users: map[int64]*FourSeaTeamUser{1: {Team: 9, Server: 1, Integral: 50, IceSoul: 70}, 2: {Team: 9, Server: 1, Integral: 30, IceSoul: 20}, 3: {Server: 2, Integral: 999}}, Teams: map[int64]*FourSeaTeam{9: {ID: 9, Leader: 1, Name: "test team", Members: map[int64]bool{1: true, 2: true}}}}
	if err := writePrivate(world, FourSeaTeamKey, teams); err != nil {
		t.Fatal(err)
	}
	for typ, want := range map[int64]string{1: "50", 2: "90"} {
		out, err := e.FourSeaRankDisplay(world, r, typ)
		if err != nil || out.RankMsg.MyValue != want || out.RankMsg.MyRank != 1 {
			t.Fatalf("rank %d: %+v %v", typ, out, err)
		}
		var decoded map[string]any
		if json.Unmarshal([]byte(out.RankMsg.RankList), &decoded) != nil {
			t.Fatal("rank JSON")
		}
	}
	p, err := e.activityProgress(r, 854)
	if err != nil {
		t.Fatal(err)
	}
	p.Joined = true
	p.Union = 7
	p.Score = 25
	p.UnionName = "test union"
	if err = saveActivityProgress(r, 854, p); err != nil {
		t.Fatal(err)
	}
	out, err := e.ActivityRankList(r, nil, 854, 2, 0)
	if err != nil || out.RankMsg.MyValue != "25" {
		t.Fatal("feast union", out, err)
	}
	d := snakeDefinition()
	if len(d.Conditions[0].Paid) != 2 {
		t.Fatal("missing snake premium columns")
	}
	progress, err := e.activityProgress(r, 837)
	if err != nil {
		t.Fatal(err)
	}
	configs, _ := e.genericConditions(r, d, progress)
	if configs[0].(map[string]any)["masterRewards"] != "101000=10;101000=20" {
		t.Fatal("native multi reward encoding")
	}
	r.Set(Key(13005, 101000), 100)
	if _, err := e.GenericActivityCommand(r, 837, "buyMall", map[string]any{"mallId": int64(5), "count": int64(1)}); err != nil {
		t.Fatal(err)
	}
	r.Set(11140, 5)
	if _, err := e.GenericActivityCommand(r, 837, "getFundsAward", map[string]any{"conditionIdList": []any{int64(1)}}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 101000)) != 110 {
		t.Fatal("fund cost or reward mismatch")
	}
	if _, err := e.GenericActivityCommand(r, 837, "getFundsAward", map[string]any{"conditionIdList": []any{int64(1)}}); err == nil {
		t.Fatal("duplicate fund reward")
	}
}
