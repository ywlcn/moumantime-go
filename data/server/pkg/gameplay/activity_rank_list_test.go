package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func activityRankRows(t *testing.T, r *ActivityRankListResult) []ActivityRankListRow {
	t.Helper()
	var data struct {
		RankInfo []ActivityRankListRow `json:"rankInfo"`
	}
	if err := json.Unmarshal([]byte(r.RankMsg.RankList), &data); err != nil || data.RankInfo == nil {
		t.Fatal(r, err)
	}
	return data.RankInfo
}
func TestActivityRankListCommittedScoresPeriodIdentityAndRefusals(t *testing.T) {
	e := ployTestEngine(t)
	now := int64(1800000000)
	e.Now = func() time.Time { return time.Unix(now, 0) }
	start, _, _ := e.activityPeriod()
	now = start + 100
	makeRole := func(id, score, server int64) *storage.Role {
		r := &storage.Role{ID: id, Account: fmt.Sprintf("rank-list-%d", id), Attributes: map[string]any{}}
		r.Set(1061, server)
		r.Set(5001, score)
		r.Set(Key(2004, 5019), 1)
		if err := e.GenericActivityObserve(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	actor := makeRole(5, 10, 1)
	a := makeRole(1, 20, 1)
	b := makeRole(2, 20, 1)
	foreign := makeRole(3, 900, 2)
	zero := makeRole(4, 0, 1)
	stale := makeRole(6, 800, 1)
	p, _ := e.activityProgress(stale, 802)
	p.Period -= 7 * 86400
	if err := saveActivityProgress(stale, 802, p); err != nil {
		t.Fatal(err)
	}
	notJoined := makeRole(7, 700, 1)
	p, _ = e.activityProgress(notJoined, 802)
	p.Joined = false
	if err := saveActivityProgress(notJoined, 802, p); err != nil {
		t.Fatal(err)
	}
	actor.Set(5001, 999999)
	roles := []*storage.Role{a, b, foreign, zero, stale, notJoined, actor, a, nil}
	before, _ := json.Marshal(actor)
	r, err := e.ActivityRankList(actor, roles, 802, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := activityRankRows(t, r)
	if len(rows) != 30 || rows[0].PlayerID != 1 || rows[1].PlayerID != 2 || rows[2].PlayerID != 5 || rows[2].Value != "10" || r.RankMsg.MyRank != 3 || r.RankMsg.MyValue != "10" {
		t.Fatal(r, rows)
	}
	var mine ActivityRankListRow
	if err := json.Unmarshal([]byte(r.RankMsg.MyRankMsg), &mine); err != nil || mine.PlayerID != actor.ID || mine.Rank != 3 {
		t.Fatal(mine, err)
	}
	if _, err := e.ActivityRankList(actor, roles, 802, 101, 0); err != nil {
		t.Fatal("actual configured tid", err)
	}
	for _, query := range [][3]int64{{802, 2, 0}, {802, 3, 0}, {802, 1, 1}, {804, 1, 0}, {999, 1, 0}, {801, 1, 0}} {
		if _, err := e.ActivityRankList(actor, roles, query[0], query[1], query[2]); err == nil {
			t.Fatal("unsupported rank succeeded", query)
		}
	}
	after, _ := json.Marshal(actor)
	if string(before) != string(after) {
		t.Fatal("rank query changed committed score or assets")
	}
	_, end, _ := e.activityPeriod()
	now = end + 1
	if err := e.GenericActivityObserve(actor); err != nil {
		t.Fatal(err)
	}
	r, err = e.ActivityRankList(actor, roles, 802, 1, 0)
	if err != nil || r.RankMsg.MyValue != "10" {
		t.Fatal("settlement rewrote frozen score", r, err)
	}
	now = start + 7*86400 + 100
	r, err = e.ActivityRankList(actor, roles, 802, 1, 0)
	if err != nil || len(activityRankRows(t, r)) != 30 || r.RankMsg.MyValue != "0" || r.RankMsg.MyRank != 0 || r.RankMsg.MyRankMsg != "null" {
		t.Fatal("new period invented old participants", r, err)
	}
	for _, row := range activityRankRows(t, r) {
		if row.PlayerID >= 0 {
			t.Fatal("old real participant leaked", row)
		}
	}
}
func TestActivityRankListPetActualPeriodAndRankBeyondVisibleLimit(t *testing.T) {
	e := ployTestEngine(t)
	e.Now = func() time.Time { return time.Unix(1800000000, 0) }
	period, _, _ := e.activityPeriod()
	makeRole := func(id, score int64) *storage.Role {
		r := &storage.Role{ID: id, Account: fmt.Sprintf("rank-pet-%d", id), Attributes: map[string]any{}, State: map[string]int64{"petFight:period": period}}
		r.Set(1061, 1)
		r.Set(Key(2004, 975), 1)
		r.Set(3115, score)
		return r
	}
	actor := makeRole(500, 1)
	roles := []*storage.Role{}
	for i := int64(1); i <= 101; i++ {
		roles = append(roles, makeRole(i, 300-i))
	}
	old := makeRole(600, 99999)
	old.State["petFight:period"] -= 7 * 86400
	roles = append(roles, old)
	locked := makeRole(601, 99999)
	locked.Set(Key(2004, 975), 0)
	roles = append(roles, locked)
	r, err := e.ActivityRankList(actor, roles, 809, 411, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := activityRankRows(t, r)
	if len(rows) != 100 || r.RankMsg.MyRank != 102 || r.RankMsg.MyValue != "1" || rows[0].PlayerID != 1 || rows[99].Rank != 100 {
		t.Fatal("visible truncation lost own authoritative position", r, rows)
	}
	if _, err := e.ActivityRankList(actor, roles, 809, 1, 0); err != nil {
		t.Fatal(err)
	}
	actor.State["petFight:period"] -= 7 * 86400
	r, err = e.ActivityRankList(actor, roles, 809, 1, 0)
	if err != nil || r.RankMsg.MyValue != "0" || r.RankMsg.MyRank != 0 {
		t.Fatal("old pet score leaked", r, err)
	}
}
