package gameplay

import (
	"encoding/json"
	"os"
	"testing"
)

func TestBudoReportOwnershipReadOnly(t *testing.T) {
	e := teamPveTestEngine(t)
	a, _ := budoGuessFixture(e, "private-budo-account")
	result, err := e.BudoReport(a, 864)
	if err != nil || len(result.(map[string]any)["reportMsgList"].([]BudoReport)) != 0 {
		t.Fatal("empty reports", err)
	}
	p := BudoReports{Account: a.Account, RoleID: a.ID, Reports: []BudoReport{{TargetID: 2, Win: true, MyScore: 10, Score: 3, EnemyScore: 7, EnemyLoseScore: -3, Time: e.Sec() - 20, ReplyID: "verified-replay-old"}, {TargetID: 3, Defend: true, Win: false, MyScore: 8, Score: -2, EnemyScore: 9, EnemyLoseScore: 2, Time: e.Sec() - 10, ReplyID: "verified-replay-new"}}}
	if err = writePrivate(a, BudoReportsKey, p); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(a)
	result, err = e.BudoReport(a, 864)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(a)
	if string(before) != string(after) {
		t.Fatal("query mutated state")
	}
	rows := result.(map[string]any)["reportMsgList"].([]BudoReport)
	if len(rows) != 2 || rows[0].ReplyID != "verified-replay-new" {
		t.Fatal("order", rows)
	}
	if path := os.Getenv("BUDO_REPORT_FIXTURE_OUT"); path != "" {
		b, _ := json.Marshal(result)
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p.Account = "other"
	_ = writePrivate(a, BudoReportsKey, p)
	if _, err = e.BudoReport(a, 864); !IsRefusal(err) {
		t.Fatal("cross-account report", err)
	}
	p.Account = a.Account
	p.Reports[0].ReplyID = ""
	_ = writePrivate(a, BudoReportsKey, p)
	if _, err = e.BudoReport(a, 864); !IsRefusal(err) {
		t.Fatal("fabricated replay", err)
	}
}
