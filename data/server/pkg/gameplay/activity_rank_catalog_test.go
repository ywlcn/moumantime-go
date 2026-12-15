package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityRankCatalogNativeParametersAndSettlement(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1800000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	start, end, _ := e.activityPeriod()
	now = start + 10
	r := &storage.Role{ID: 123, Account: "rank-catalog-owner", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(7001, "owner")
	r.Set(1052, 88)
	for _, id := range []int64{8013, 5022} {
		r.Set(Key(2004, id), 1)
	}
	for _, id := range []int64{843, 854} {
		p, _ := e.activityProgress(r, id)
		p.Joined = true
		p.Score = 194
		p.Union = 88
		p.UnionName = "真联盟"
		p.UnionJob = 1
		if err := saveActivityProgress(r, id, p); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := json.Marshal(r)
	fixtures := map[string]any{}
	for _, q := range [][3]int64{{854, 2201, 262}, {854, 2202, 262}, {854, 2, 0}, {843, 460, 149}} {
		out, err := e.ActivityRankList(r, []*storage.Role{nil, r}, q[0], q[1], q[2])
		if err != nil {
			t.Fatal(q, err)
		}
		var rows struct{ RankInfo []map[string]any }
		if err = json.Unmarshal([]byte(out.RankMsg.RankList), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows.RankInfo) != 30 || out.RankMsg.MyRank != 1 || out.RankMsg.MyValue != "194" {
			t.Fatal(q, out)
		}
		fixtures[fmt.Sprint(q[1])] = out
	}
	for _, q := range [][3]int64{{854, 2202, 149}, {854, 2202, 1}, {843, 460, 262}} {
		if _, err := e.ActivityRankList(r, nil, q[0], q[1], q[2]); !IsRefusal(err) {
			t.Fatal("invalid partition", q, err)
		}
	}
	after, _ := json.Marshal(r)
	if string(before) != string(after) {
		t.Fatal("display query changed role")
	}
	detail, err := e.GenericActivityDetail(r, 843)
	if err != nil {
		t.Fatal(err)
	}
	cfg := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["rankConfig"].([]any)
	if len(cfg) != 6 {
		t.Fatalf("expected six reward tiers: %d", len(cfg))
	}
	fixtures["rankConfig"] = cfg
	if file := os.Getenv("SHIGUANG_RANK_CATALOG_FIXTURE"); file != "" {
		b, err := json.Marshal(fixtures)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i, tier := range activityRankCatalog.RewardTiers {
		if cfg[i].(map[string]any)["params"] != fmt.Sprintf("%d|%d|0|0", tier.From, tier.To) {
			t.Fatal("preview tier mismatch")
		}
		for _, reward := range tier.Rewards {
			if e.Config.Get("Item", reward.Item) == nil {
				t.Fatal("unknown reward", reward)
			}
		}
	}
	if _, err = e.GenericActivityQuery(r, nil, 843, "getRankReward", map[string]any{"rankTid": int64(460)}); !IsRefusal(err) {
		t.Fatal("early claim accepted")
	}
	now = end + 1
	old := map[int64]int64{}
	for _, p := range genericRankRewards(1) {
		old[p.Item] = Get(r, Key(13005, p.Item))
	}
	if _, err = e.GenericActivityQuery(r, nil, 843, "getRankReward", map[string]any{"rankTid": int64(460)}); err != nil {
		t.Fatal(err)
	}
	bytes, _ := json.Marshal(r)
	var reopened storage.Role
	if err = json.Unmarshal(bytes, &reopened); err != nil {
		t.Fatal(err)
	}
	for _, p := range genericRankRewards(1) {
		if Get(&reopened, Key(13005, p.Item)) != old[p.Item]+p.Count {
			t.Fatal("settlement differs from preview", p)
		}
	}
	if _, err = e.GenericActivityQuery(&reopened, nil, 843, "getRankReward", map[string]any{"rankTid": int64(460)}); !IsRefusal(err) {
		t.Fatal("repeat settlement accepted")
	}
}

func TestActivityDisplayRobotsNeverBecomeEligible(t *testing.T) {
	e := ployTestEngine(t)
	r := &storage.Role{ID: 99, Account: "empty-rank", Attributes: map[string]any{}}
	r.Set(1061, 1)
	r.Set(Key(2004, 5022), 1)
	r.Set(Key(2004, 8013), 1)
	out, err := e.ActivityRankList(r, nil, 843, 460, 149)
	if err != nil {
		t.Fatal(err)
	}
	rows := activityRankRows(t, out)
	if len(rows) != 30 || out.RankMsg.MyRank != 0 || out.RankMsg.MyValue != "0" {
		t.Fatal(out)
	}
	seen := map[int64]bool{}
	for _, row := range rows {
		if row.PlayerID >= 0 || seen[row.PlayerID] {
			t.Fatal("invalid robot", row)
		}
		seen[row.PlayerID] = true
	}
	_, end, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(end+1, 0) }
	if _, err = e.GenericActivityQuery(r, nil, 843, "getRankReward", map[string]any{"rankTid": int64(460)}); !IsRefusal(err) {
		t.Fatal("display population made actor eligible")
	}
	uid := activityRankCatalog.UnionIdBase
	cache := ActivityDisplayUnionCache(uid, 1)
	if cache == nil || cache["name"] == "" || cache["leader"].(int64) >= 0 {
		t.Fatal(cache)
	}
	if ActivityDisplayUnionCache(uid+1, 1) != nil || ActivityDisplayUnionCache(uid-100, 1) != nil {
		t.Fatal("out of range NPC accepted")
	}
	world := &storage.Role{Attributes: map[string]any{}}
	if _, err = e.UnionQuery(world, r, "getUnionDetail", map[string]any{"unionId": uid}); err != nil {
		t.Fatal(err)
	}
	reg, err := ReadUnions(world)
	if err != nil || len(reg.Guilds) != 0 {
		t.Fatal("NPC persisted as a real guild")
	}
	if _, err = e.GenericActivityQuery(r, nil, 854, "getUnionRankInfo", map[string]any{"rankTid": int64(2202), "unionId": uid, "onlyLeader": true}); err != nil {
		t.Fatal(err)
	}
}
