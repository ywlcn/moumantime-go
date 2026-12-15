package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

// The original Activity parser calls split on mall.param and condition.extendParam.
// Condition.param is a different wire field and remains an array.
func TestKyotoLionNativeParameterStrings(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC) }}
	details := []any{}
	for _, d := range []ActivityDefinition{kyotoDefinition(), lionTreasureDefinition(), transportDefinition()} {
		r := &storage.Role{ID: 1, Account: "native-parameter-test", Attributes: map[string]any{}}
		r.Set(Key(2004, d.Unlock), 1)
		detail, err := e.GenericActivityDetail(r, d.ID)
		if err != nil {
			t.Fatal(d.ID, err)
		}
		common := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)
		for _, raw := range common["mallConfig"].([]any) {
			row := raw.(map[string]any)["mallTempMsg"].(map[string]any)
			param, ok := row["param"].(string)
			if !ok {
				t.Fatalf("activity %d mall %v param must be string, got %T", d.ID, row["id"], row["param"])
			}
			if d.ID == 844 && param != "4" {
				t.Fatal("lion shop parameter changed", param)
			}
			if d.ID == 847 && param != "1" {
				t.Fatal("transport daily gifts not selectable", param)
			}
			if d.ID == 845 && row["id"] == int64(2) && param != "6|0|0" {
				t.Fatal("kyoto shop parameter changed", param)
			}
		}
		for _, raw := range common["conditionConfig"].([]any) {
			row := raw.(map[string]any)
			if _, ok := row["extendParam"].(string); !ok {
				t.Fatalf("activity %d extendParam must be string, got %T", d.ID, row["extendParam"])
			}
			if _, ok := row["param"].([]string); !ok {
				t.Fatal("condition param must remain array")
			}
		}
		details = append(details, detail)
		if d.ID == 847 {
			item := int64(171314)
			if err := e.TransportUISetting(r, Key(5317, item), 1); !IsRefusal(err) {
				t.Fatal("unowned new tag", err)
			}
			st, err := e.transportState(r)
			if err != nil {
				t.Fatal(err)
			}
			st.Goods[item] = 1
			if err = writePrivate(r, "transport:v1", st); err != nil {
				t.Fatal(err)
			}
			if err = e.TransportUISetting(r, Key(5317, item), 1); err != nil {
				t.Fatal(err)
			}
			if Get(r, Key(5317, item)) != 1 {
				t.Fatal("new tag not persisted")
			}
			if err = e.TransportUISetting(r, Key(5317, 999), 1); !IsRefusal(err) {
				t.Fatal("unknown specialty accepted", err)
			}
			if err := e.TransportUISetting(r, 4317, 847); err != nil {
				t.Fatal(err)
			}
			for _, pair := range [][2]int64{{4317, 0}, {4317, 999}, {Key(4317, 1), 847}, {3317, 847}} {
				if err := e.TransportUISetting(r, pair[0], pair[1]); !IsRefusal(err) {
					t.Fatal("invalid transport preference accepted", pair)
				}
			}
		}
	}
	if file := os.Getenv("STAGE2_DETAIL_FIXTURE"); file != "" {
		b, err := json.Marshal(details)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
