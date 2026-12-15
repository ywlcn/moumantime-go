package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestCivilizationFundsAllCatalogTransactionsAndPermanentLedger(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 25, 3, 0, 0, 0, time.UTC) // weekly settlement day
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	var fixtures []any
	for _, rule := range civilizationFunds {
		t.Run(fmt.Sprint(rule.ID), func(t *testing.T) {
			r := &storage.Role{ID: 20001, Attributes: map[string]any{}}
			d := activityDefinitionByID(rule.ID)
			r.Set(Key(2004, 1003), 1)
			r.Set(5001, 1000)
			r.Set(Key(2004, d.Unlock), 1)
			detail, err := e.GenericActivityDetail(r, d.ID)
			if err != nil {
				t.Fatal(err)
			}
			fixtures = append(fixtures, detail)
			for _, pre := range rule.Pre {
				p, _ := e.activityProgress(r, pre)
				for _, c := range activityDefinitionByID(pre).Conditions {
					p.Claim[objectiveKey(c.ID, 0)] = true
					p.Claim[objectiveKey(c.ID, 1)] = true
				}
				if err := saveActivityProgress(r, pre, p); err != nil {
					t.Fatal(err)
				}
			}
			p, _ := e.activityProgress(r, d.ID)
			for _, c := range d.Conditions {
				p.Progress[c.ID] = c.Target
			}
			saveActivityProgress(r, d.ID, p)
			args := map[string]any{"mallId": int64(1), "count": int64(1)}
			if _, err := e.GenericActivityCommand(r, d.ID, "buyMall", args); !IsRefusal(err) {
				t.Fatal("insufficient balance accepted", err)
			}
			if err := e.Grant(r, NewAward(), 101000, 10000); err != nil {
				t.Fatal(err)
			}
			if _, err := e.GenericActivityCommand(r, d.ID, "getFundsAward", nil); err != nil {
				t.Fatal(err)
			}
			free, _ := e.activityProgress(r, d.ID)
			for _, c := range d.Conditions {
				if !free.Claim[objectiveKey(c.ID, 0)] || free.Claim[objectiveKey(c.ID, 1)] {
					t.Fatal("unpaid premium or missing free reward", c.ID)
				}
			}
			if _, err := e.GenericActivityCommand(r, d.ID, "buyMall", args); err != nil {
				t.Fatal(err)
			}
			if _, err := e.GenericActivityCommand(r, d.ID, "getFundsAward", nil); err != nil {
				t.Fatal(err)
			}
			p, _ = e.activityProgress(r, d.ID)
			for _, c := range d.Conditions {
				if !p.Claim[objectiveKey(c.ID, 0)] || !p.Claim[objectiveKey(c.ID, 1)] {
					t.Fatal("reward missing", c.ID)
				}
			}
			before := Get(r, Key(13005, 101000))
			raw, _ := json.Marshal(r)
			var restored storage.Role
			if err := json.Unmarshal(raw, &restored); err != nil {
				t.Fatal(err)
			}
			now = now.AddDate(0, 0, 8)
			if _, err := e.GenericActivityCommand(&restored, d.ID, "buyMall", args); !IsRefusal(err) {
				t.Fatal("cross-week duplicate purchase", err)
			}
			if _, err := e.GenericActivityCommand(&restored, d.ID, "getFundsAward", nil); !IsRefusal(err) {
				t.Fatal("cross-week duplicate award", err)
			}
			if Get(&restored, Key(13005, 101000)) != before {
				t.Fatal("duplicate mutated balance")
			}
		})
	}
	if target := os.Getenv("FUND_WIRE_OUTPUT"); target != "" {
		raw, err := json.Marshal(fixtures)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(target, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCivilizationFundActualCountersAndUnlock(t *testing.T) {
	r := &storage.Role{ID: 20001, Attributes: map[string]any{}}
	e := &Engine{Now: func() time.Time { return time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC) }}
	for _, rule := range civilizationFunds {
		switch rule.Metric {
		case "direct":
			r.Set(rule.Attribute, 123)
		case "count", "sum":
			r.Set(Key(rule.Attribute, 345), 3)
		}
		if rule.Metric == "direct" && civilizationFundValue(r, rule.ID) != 123 {
			t.Fatal(rule.ID)
		}
		if rule.Metric == "count" && civilizationFundValue(r, rule.ID) != 1 {
			t.Fatal(rule.ID)
		}
		if rule.Metric == "sum" && civilizationFundValue(r, rule.ID) != 3 {
			t.Fatal(rule.ID)
		}
	}
	d := activityDefinitionByID(600)
	r.Set(Key(2004, d.Unlock), 1)
	if _, err := e.genericDefinition(r, 600); !IsRefusal(err) {
		t.Fatal("missing top-level unlock accepted")
	}
	r.Set(Key(2004, 1003), 1)
	if _, err := e.genericDefinition(r, 600); err != nil {
		t.Fatal(err)
	}
}
