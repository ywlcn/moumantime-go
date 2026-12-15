package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRocketMakeToExplore(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 84101, Account: "rocket-chain", Attributes: map[string]any{}}
	r.Set(Key(2004, 8034), true)
	r.Set(1061, 1)
	r.Set(Key(13005, 181002), 1)
	w := &storage.Role{Attributes: map[string]any{}}
	if err = e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	if _, err = e.RocketMake(w, r, "make", RocketMakeInput{Count: 1}); err != nil {
		t.Fatal(err)
	}
	var item int64
	for i := int64(181003); i <= 181014; i++ {
		if Get(r, Key(13005, i)) > 0 {
			item = i
			break
		}
	}
	if item == 0 {
		t.Fatal("manufacture produced no rocket")
	}
	if _, err = e.RocketMake(w, r, "launch", RocketMakeInput{ItemID: item}); err != nil {
		t.Fatal(err)
	}
	u, err := rocketWorld(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range u.Launches {
		now = time.Unix(x.End, 0)
	}
	if _, err = e.RocketMake(w, r, "settle", RocketMakeInput{}); err != nil {
		t.Fatal(err)
	}
	var ship int64
	for i := int64(182001); i <= 182003; i++ {
		if Get(r, Key(13005, i)) > 0 {
			ship = i
			break
		}
	}
	if ship == 0 {
		t.Fatal("completed flight produced no exploration ship")
	}
	_, cutoff, _, _ := e.RocketWindow()
	now = time.Unix(cutoff, 0)
	if err = e.GenericActivityObserve(r); err != nil {
		t.Fatal(err)
	}
	explore := RocketExploreWorldInitial("rocket-chain-world")
	if _, err = e.RocketExplore(explore, r, []*storage.Role{r}, "enter", gameconfig.Row{"activityId": RocketActivityID}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.RocketExplore(explore, r, []*storage.Role{r}, "launchShip", gameconfig.Row{"activityId": RocketActivityID, "itemId": ship}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, ship)) != 0 || Get(r, 3335) != 1 {
		t.Fatal("produced ship was not consumed exactly once")
	}
}

func TestRocketSharedConfig(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC) }}
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{}}}
	e.decorateRocket(detail)
	start, _, _, _ := e.RocketWindow()
	detail["start"] = start
	detail["makeStage"] = e.RocketStage(1)
	detail["exploreStage"] = e.RocketStage(2)
	if p := os.Getenv("FAST_ROCKET_CONFIG"); p != "" {
		b, er := json.Marshal(detail)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, b, 0600); er != nil {
			t.Fatal(er)
		}
	}
}

func TestRocketExploreStagesQualificationAndVisitors(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, makeEnd, end, showEnd := e.RocketWindow()
	if makeEnd-start != 3*86400 || end-makeEnd != 3*86400 || showEnd-end != 86400 {
		t.Fatal("stage durations")
	}
	role := func(id int64) *storage.Role {
		r := &storage.Role{ID: id, Account: "rocket-test", Attributes: map[string]any{}}
		r.Set(Key(2004, 8034), true)
		r.Set(1061, 1)
		return r
	}
	p, v, foreign := role(11), role(12), role(13)
	foreign.Set(1061, 2)
	if err = e.RocketRecordMakeScore(p, 10); err != nil {
		t.Fatal(err)
	}
	if err = e.RocketRecordMakeScore(foreign, 999); err != nil {
		t.Fatal(err)
	}
	if err = e.RocketRecordMakeScore(p, 9); err == nil {
		t.Fatal("decreasing score accepted")
	}
	w := RocketExploreWorldInitial("rocket-world")
	call := func(r *storage.Role, op string, args gameconfig.Row) (any, error) {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = RocketActivityID
		return e.RocketExplore(w, r, []*storage.Role{p, v, foreign}, op, args)
	}
	if _, err = call(p, "launchShip", gameconfig.Row{"itemId": 182001}); err == nil {
		t.Fatal("premature exploration")
	}
	now = time.Unix(makeEnd, 0)
	if e.RocketMaking() || !e.RocketExploring() {
		t.Fatal("boundary phase")
	}
	if err = e.RocketRecordMakeScore(p, 11); err == nil {
		t.Fatal("late score accepted")
	}
	data, err := call(v, "enter", nil)
	if err != nil {
		t.Fatal(err)
	}
	list := data.(map[string]any)["pioneerList"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["playerId"] != p.ID {
		t.Fatalf("qualification %#v", list)
	}
	if _, err = call(p, "enter", nil); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		r          *storage.Role
		kind, want int64
	}{{p, 1084, 1}, {p, 1085, 0}, {v, 1084, 0}, {v, 1085, 1}} {
		n, er := e.Value(test.r, []any{test.kind, []any{}})
		if er != nil || n != test.want {
			t.Fatalf("condition %d %d %v", test.kind, n, er)
		}
	}
	for _, id := range []int64{7301, 7304} {
		if err = e.Guide(p, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{7303, 7305} {
		if err = e.Guide(v, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = call(v, "launchShip", gameconfig.Row{"itemId": 182001}); err == nil {
		t.Fatal("visitor launch")
	}
	p.Set(Key(13005, 182001), 1)
	data, err = call(p, "launchShip", gameconfig.Row{"itemId": 182001})
	if err != nil {
		t.Fatal(err)
	}
	planet := data.(map[string]any)["planet"].(map[string]any)
	id := planet["planetId"].(int64)
	if Get(p, Key(13005, 182001)) != 0 || Get(p, Key(13005, 182004)) != 1 {
		t.Fatal("launch inventory")
	}
	if _, err = call(v, "settlePlanet", gameconfig.Row{"planetId": id}); err != nil {
		t.Fatal(err)
	}
	if Get(v, Key(13005, 100000)) != 100 {
		t.Fatal("visit award")
	}
	if _, err = call(v, "settlePlanet", gameconfig.Row{"planetId": id}); err == nil {
		t.Fatal("duplicate visit")
	}
	if _, err = call(v, "claimPioneerAward", gameconfig.Row{"targetPlayerId": p.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(v, "claimPioneerAward", gameconfig.Row{"targetPlayerId": p.ID}); err == nil {
		t.Fatal("duplicate milestone")
	}
	data, err = call(v, "playerInfo", gameconfig.Row{"targetPlayerIdList": []any{p.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if data.(map[string]any)["list"].([]any)[0].(map[string]any)["claimedPioneerCount"] != int64(1) {
		t.Fatal("viewer-specific claim state")
	}
	flag := cfg.Tables["GalaxyEmpireFlag"][0].N("tid")
	args := gameconfig.Row{"empireName": "测试帝国", "empireMotto": "探索星空", "empireFlagId": flag}
	if _, err = call(p, "setEmpire", args); err != nil {
		t.Fatal(err)
	}
	if _, err = call(p, "setEmpire", args); err == nil {
		t.Fatal("immutable confirmation")
	}
	now = time.Unix(end, 0)
	for _, rank := range []int64{2810, 2811, 2812} {
		list, er := e.RocketRankList(p, []*storage.Role{v, foreign}, rank, w)
		if er != nil || list.RankMsg.MyRank != 1 {
			t.Fatalf("rank %d %+v %v", rank, list, er)
		}
		if _, er = e.RocketRank(p, nil, "getRankReward", map[string]any{"rankTid": rank}); er != nil {
			t.Fatal(er)
		}
		if _, er = e.RocketRank(p, nil, "getRankReward", map[string]any{"rankTid": rank}); er == nil {
			t.Fatal("duplicate rank claim")
		}
	}
	if e.RocketExploring() || e.RocketStage(2)["stageType"] != int64(4) {
		t.Fatal("settlement boundary")
	}
	if _, err = call(p, "settlePlanet", gameconfig.Row{"planetId": id}); err == nil {
		t.Fatal("expired visit")
	}
	now = time.Unix(showEnd, 0)
	data, err = call(p, "enter", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.(map[string]any)["pioneerList"].([]any)) != 0 {
		t.Fatal("prior period participants leaked")
	}
}
