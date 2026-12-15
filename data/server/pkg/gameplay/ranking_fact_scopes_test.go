package gameplay

import (
	"testing"
	"time"
)

func TestRankingFactScopesPreserveLedgerAndArchiveDomain(t *testing.T) {
	e := unionMetadataEngine(t)
	now := time.Unix(1800000000, 0)
	e.Now = func() time.Time { return now }
	ages := e.AgeRankingIDs()
	want := 0
	for _, row := range e.Config.Tables["Age"] {
		if !row.B("ignore_rank") {
			want++
		}
	}
	if len(ages) != want || len(ages) < 2 {
		t.Fatalf("all ranked ages missing: %v", ages)
	}
	ids, min, max := e.RankSummaryScope()
	if min+6*86400 != now.Unix()-7*86400 || max+6*86400 != now.Unix() {
		t.Fatalf("settlement bounds %d %d", min, max)
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate activity %d", id)
		}
		seen[id] = true
	}
	for _, d := range genericActivityDefinitions() {
		row := e.Config.Get("Rank", d.Rank)
		wanted := d.Publish && d.Rank > 0 && row != nil && row.N("item") == 0
		if seen[d.ID] != wanted {
			t.Fatalf("activity %d included=%v want=%v", d.ID, seen[d.ID], wanted)
		}
	}
}
