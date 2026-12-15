package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

// This checks evaluator coverage, not end-to-end completion of the associated features.
// An optional report path makes gaps reviewable without weakening the required mainline check.
func TestTaskConditionCoverage(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	type coverage struct {
		Total     int               `json:"total"`
		Supported int               `json:"supported"`
		Missing   map[int64][]int64 `json:"missingConditionTaskIDs"`
	}
	report := map[string]*coverage{}
	for _, table := range []string{"Task", "ComTask", "Guide"} {
		c := &coverage{Missing: map[int64][]int64{}}
		report[table] = c
		for _, row := range cfg.Tables[table] {
			cons := []any{row["need_con"]}
			if table == "Guide" {
				cons = row.A("unlock_con")
			}
			c.Total++
			supported := true
			for _, con := range cons {
				if _, err := e.Value(r, con); err != nil {
					kind, _ := Args(con)
					c.Missing[kind] = append(c.Missing[kind], row.N("tid"))
					supported = false
					if table == "Task" || (table == "ComTask" && row.N("lib") >= 1001 && row.N("lib") <= 1010) {
						t.Errorf("required %s %d: %v", table, row.N("tid"), err)
					}
				}
			}
			if supported {
				c.Supported++
			}
		}
		t.Logf("%s: %d/%d condition evaluators supported, %d missing kinds", table, c.Supported, c.Total, len(c.Missing))
	}
	if path := os.Getenv("SHIGUANG_TASK_COVERAGE_REPORT"); path != "" {
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(b, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
