package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestRankSummaryUsesSettledAuthoritativeScores(t *testing.T) {
	e := unionMetadataEngine(t)
	start, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(start+6*86400+1, 0) }
	actor := &storage.Role{ID: 9, Account: "summary-actor", Attributes: map[string]any{}}
	actor.Set(1061, 1)
	archive := &storage.Role{ID: 9000000000014, Account: "\x00summary-test", Attributes: map[string]any{}}
	roles := []*storage.Role{}
	for i, score := range []int64{20, 40, 40} {
		r := &storage.Role{ID: int64(i + 1), Account: "participant", Attributes: map[string]any{}}
		r.Set(1061, 1)
		if err := saveActivityProgress(r, 802, &ActivityProgress{Period: start, Joined: true, Score: score}); err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r)
	}
	out, err := e.RankSummary(actor, archive, roles)
	if err != nil || len(out.SummaryInfoList) != 1 {
		t.Fatal(out, err)
	}
	top := out.SummaryInfoList[0]
	if top.EntityID != 2 || top.Score != 40 || top.ActivityID != 802 || top.ActivityType != 145 || top.RankType != 101 || top.ActivityEndTime != (start+6*86400)*1000 {
		t.Fatal(top)
	}
	// The archive is immutable: later role changes cannot rewrite a champion.
	if err := saveActivityProgress(roles[0], 802, &ActivityProgress{Period: start, Joined: true, Score: 999}); err != nil {
		t.Fatal(err)
	}
	out, err = e.RankSummary(actor, archive, roles)
	if err != nil || out.SummaryInfoList[0].EntityID != 2 {
		t.Fatal("settlement changed", out, err)
	}
	actor.Set(1061, 2)
	out, err = e.RankSummary(actor, archive, roles)
	if err != nil || out.SummaryInfoList == nil || len(out.SummaryInfoList) != 0 {
		t.Fatal("cross-server summary leak", out, err)
	}
	actor.Set(1061, 1)
	e.Now = func() time.Time { return time.Unix(start+14*86400, 0) }
	out, err = e.RankSummary(actor, archive, nil)
	if err != nil || len(out.SummaryInfoList) != 0 {
		t.Fatal("expired summary retained", out, err)
	}
}
