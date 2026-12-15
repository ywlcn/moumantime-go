package gameplay

import (
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionBossCombatBoxesAndDayBoundary(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 10000000001, Account: "boss-a", Attributes: map[string]any{}}
	b := &storage.Role{ID: 10000000002, Account: "boss-b", Attributes: map[string]any{}}
	shared := &storage.Role{ID: 9000000000003, Account: "shared", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{r.Account: r, b.Account: b, shared.Account: shared}
	g := &UnionData{ID: 1000001, Level: 1, Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account, Job: 1}, b.ID: {ID: b.ID, Account: b.Account, Job: 4}}}
	for _, v := range []*storage.Role{r, b} {
		v.Set(Key(2004, 116), 1)
		v.Set(Key(2004, 2031), 1)
		v.Set(Key(2004, 2032), 1)
	}
	r.Set(Key(1022, 102001), 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(10022, 102001), 10000000)
	r.Set(Key(11022, 102001), 100000000)
	e.unionBossDay(g)
	// Start one health point before a stage; the fight must cross an actual
	// shared threshold and preserve that initial bar in the client's report.
	g.Boss.Mile = 99
	g.Boss.LeftHP = 1
	if err = writePrivate(shared, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{g.ID: g}}); err != nil {
		t.Fatal(err)
	}
	call := func(actor *storage.Role, op string, args map[string]any) (any, error) {
		return e.UnionCommand(shared, roles, actor, "boss:"+op, args)
	}
	v, err := call(r, "fight", nil)
	if err != nil {
		t.Fatal(err)
	}
	result := v.(map[string]any)["result"].(map[string]any)
	if result["type"] != 5 {
		t.Fatal("client requires report type 5 (UI option type 9 is distinct)")
	}
	if result["damage"].(int64) <= 0 || result["round"].(int) > 15 {
		t.Fatal("damage/round limit", result)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(result["report"].(string)), &report); err != nil {
		t.Fatal(err)
	}
	if report.Fighters[1].Params[0] != 1 || report.Fighters[1].Params[1] != 99 {
		t.Fatal("client initial bar missing")
	}
	if Get(r, 28052) <= 99 || Get(b, 28052) != Get(r, 28052) || Get(r, 1111) != 1 {
		t.Fatal("shared mile/count not synchronized")
	}
	if Get(r, 36052) != 1 || Get(b, 36052) != 1 || Get(r, 35052) != result["damage"].(int64) {
		t.Fatal("weekly boss report fields not projected to members")
	}
	rank, err := e.UnionRankByTid(r, shared, nil, 202, 3)
	if err != nil || rank.MyRank != 1 || rank.MyValue != result["damage"].(int64) {
		t.Fatal("weekly boss rank", rank, err)
	}
	if _, err = call(r, "fight", nil); err == nil {
		t.Fatal("daily cap bypassed")
	}
	v, err = call(r, "getBoxAwardInfo", map[string]any{"stageTid": int64(2)})
	if err != nil {
		t.Fatal(err)
	}
	box := v.(UnionBossBox)
	if box.RewardCount != 2 || box.Count != 3 || len(box.Records) != 0 {
		t.Fatal("trigger quota", box)
	}
	if len(box.RoleIDs) != 2 || box.RoleIDs[0] != r.ID || box.RoleIDs[1] != b.ID {
		t.Fatal("client one-key eligibility snapshot missing", box.RoleIDs)
	}
	personal, err := e.RoleRank(r, []*storage.Role{r, b}, 115, 100)
	if err != nil || personal.MyValue != Get(r, 3111) || personal.MyRank != 1 {
		t.Fatal("current-day personal rank", personal, err)
	}
	claim, err := call(r, "gainBoxAward", map[string]any{"stageTid": int64(2), "index": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	record := claim.(map[string]any)["record"].(UnionBossRecord)
	if e.Config.Get("Item", record.AwardID) == nil || claim.(map[string]any)["bigAward"] != true {
		t.Fatal("client record requires raw item ID and rare flag", record)
	}
	legacy := &UnionBossBox{Records: []UnionBossRecord{{AwardID: Key(13005, record.AwardID)}}}
	if e.unionBossBoxView(legacy, r.ID).Records[0].AwardID != record.AwardID {
		t.Fatal("legacy record projection")
	}
	if _, err = call(b, "gainBoxAward", map[string]any{"stageTid": int64(2), "index": int64(1)}); err == nil {
		t.Fatal("double box claim")
	}
	if _, err = call(b, "gainBoxAward", map[string]any{"stageTid": int64(2), "index": int64(2)}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(b, "gainBoxAward", map[string]any{"stageTid": int64(2), "index": int64(3)}); err == nil {
		t.Fatal("member quota bypassed")
	}
	if _, err = call(r, "oneKeyGainBox", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = call(r, "oneKeyGainBox", nil); err == nil {
		t.Fatal("empty bulk claim accepted")
	}
	if _, err = call(r, "gainDmgAward", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = call(r, "gainDmgAward", nil); err == nil {
		t.Fatal("duplicate damage reward")
	}
	encoded, _ := json.Marshal(shared)
	var reloaded storage.Role
	if err = json.Unmarshal(encoded, &reloaded); err != nil {
		t.Fatal(err)
	}
	registry, err := ReadUnions(&reloaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.Guilds[g.ID].Boss.Boxes[2].Records) != 3 {
		t.Fatal("claim persistence")
	}
	now = now.Add(24 * time.Hour)
	personal, err = e.RoleRank(r, []*storage.Role{r, b}, 115, 100)
	if err != nil || personal.MyValue != 0 || len(personal.List) != 0 {
		t.Fatal("offline previous-day damage leaked into personal ranking", personal, err)
	}
	v, err = call(r, "getBoxAwardList", nil)
	if err != nil || len(v.([]UnionBossBox)) != 0 {
		t.Fatal("daily box reset", err)
	}
	if Get(r, 1111) != 0 || Get(r, 3111) != 0 || Get(r, 28052) != 0 {
		t.Fatal("daily combat reset")
	}
	rank, err = e.UnionRankByTid(r, shared, nil, 202, 3)
	if err != nil || rank.MyValue <= 0 {
		t.Fatal("daily reset erased weekly damage")
	}
	now = time.Date(2026, 10, 24, 4, 0, 0, 0, time.UTC)
	if _, err = call(r, "fight", nil); err == nil {
		t.Fatal("weekend fight accepted")
	}
	now = now.Add(7 * 24 * time.Hour)
	rank, err = e.UnionRankByTid(r, shared, nil, 202, 3)
	if err != nil || len(rank.List) != 0 {
		t.Fatal("old week leaked into ranking")
	}
}

func TestUnionBossRankProjectionTiesAndWeekExpiry(t *testing.T) {
	now := time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC)
	e := &Engine{Now: func() time.Time { return now }}
	r := &storage.Role{ID: 12, Account: "rank-b", Attributes: map[string]any{}}
	shared := &storage.Role{Attributes: map[string]any{}}
	week := ((e.Sec()+28800)/86400 + 3) / 7
	u := &UnionRegistry{Guilds: map[int64]*UnionData{}}
	for _, id := range []int64{1, 2, 3, 4} {
		u.Guilds[id] = &UnionData{ID: id, BossWeek: week, BossWeekDamage: 100, Members: map[int64]UnionMember{id + 10: {ID: id + 10}}}
	}
	u.Guilds[3].BossWeek-- // An offline guild's old score is not eligible.
	u.Guilds[4].Members = map[int64]UnionMember{}
	if err := writePrivate(shared, "unions", u); err != nil {
		t.Fatal(err)
	}
	rank, err := e.UnionRankByTid(r, shared, nil, 202, 1)
	if err != nil || len(rank.List) != 1 || rank.List[0].ID != 1 || rank.MyRank != 2 || Get(r, 36052) != 2 || Get(r, 35052) != 100 {
		t.Fatal("ties, list truncation or member rank projection", rank, err)
	}
	now = now.Add(7 * 24 * time.Hour)
	rank, err = e.UnionRankByTid(r, shared, nil, 202, 10)
	if err != nil || len(rank.List) != 0 || Get(r, 35052) != 0 || Get(r, 36052) != 0 {
		t.Fatal("stale week rank survived", rank, err)
	}
}
