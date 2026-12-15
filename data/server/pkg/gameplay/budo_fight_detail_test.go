package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBudoArchivedFightScopeAndIntegrity(t *testing.T) {
	e := &Engine{Now: func() time.Time { return time.Unix(1000, 0) }}
	a := &storage.Role{ID: 11, Account: "reader", Attributes: map[string]any{}}
	a.Set(1061, 1)
	a.Set(Key(2004, 5070), 1)
	w := &storage.Role{ID: 9000000000864, Account: "world", Attributes: map[string]any{}}
	base := BudoFightArchive{Server: 1, Readers: map[int64]string{11: "reader"}, Matches: []BudoArchivedMatch{{Area: 1, Branch: 2, Round: 3, Session: 4, CompletedAt: 950, Detail: BudoFightDetail{LeftRole: 21, RightRole: 22, WinRole: 21, ReportList: []BudoFightReport{{BeginTime: 800, OverTime: 850, WinRoleID: 22, ReplayID: "fixture-first"}, {BeginTime: 900, OverTime: 950, WinRoleID: 21, ReplayID: "fixture-second"}}}}}}
	if err := writePrivate(w, BudoFightArchiveKey, base); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal([]*storage.Role{a, w})
	got, err := e.BudoArchivedFight(w, a, 864, 1, 2, 3, 4)
	if err != nil || got.WinRole != 21 || len(got.ReportList) != 2 || got.ReportList[0].ReplayID != "fixture-first" {
		t.Fatal(got, err)
	}
	after, _ := json.Marshal([]*storage.Role{a, w})
	if string(before) != string(after) {
		t.Fatal("query changed state")
	}
	for name, mutate := range map[string]func(*BudoFightArchive){
		"foreign server":                    func(p *BudoFightArchive) { p.Server = 2 },
		"foreign account":                   func(p *BudoFightArchive) { p.Readers[11] = "other" },
		"missing match":                     func(p *BudoFightArchive) { p.Matches = nil },
		"future":                            func(p *BudoFightArchive) { p.Matches[0].CompletedAt = 1001 },
		"duplicate selector":                func(p *BudoFightArchive) { p.Matches = append(p.Matches, p.Matches[0]) },
		"empty list crashes consumer timer": func(p *BudoFightArchive) { p.Matches[0].Detail.ReportList = nil },
		"foreign winner":                    func(p *BudoFightArchive) { p.Matches[0].Detail.WinRole = 99 },
		"missing replay":                    func(p *BudoFightArchive) { p.Matches[0].Detail.ReportList[0].ReplayID = "" },
		"foreign bout winner":               func(p *BudoFightArchive) { p.Matches[0].Detail.ReportList[0].WinRoleID = 99 },
		"overlapping chronology":            func(p *BudoFightArchive) { p.Matches[0].Detail.ReportList[1].BeginTime = 820 },
		"duplicate replay":                  func(p *BudoFightArchive) { p.Matches[0].Detail.ReportList[1].ReplayID = "fixture-first" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(base)
			var p BudoFightArchive
			_ = json.Unmarshal(raw, &p)
			mutate(&p)
			_ = writePrivate(w, BudoFightArchiveKey, p)
			if _, err := e.BudoArchivedFight(w, a, 864, 1, 2, 3, 4); !IsRefusal(err) {
				t.Fatal("accepted invalid archive", err)
			}
		})
	}
}
