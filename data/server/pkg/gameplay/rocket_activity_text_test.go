package gameplay

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRocketSpacesuitNamesAndEconomyUnchanged(t *testing.T) {
	e := teamPveTestEngine(t)
	detail := map[string]any{"detailConfig": map[string]any{"commonConfig": map[string]any{}}}
	e.decorateRocket(detail)
	var unique map[string]any
	if err := json.Unmarshal([]byte(detail["detailConfig"].(map[string]any)["uniqueConfig"].(string)), &unique); err != nil {
		t.Fatal(err)
	}
	rows := unique["t_s_activity_kuafu_spacesuit"].([]any)
	names := []string{"普通宇航服", "高级宇航服", "特级宇航服"}
	for i, raw := range rows {
		row := raw.(map[string]any)
		if row["spacesuitName"] != names[i] || row["itemId"] != float64(181015+i) || row["berthAward"] != "181001=2" || row["liftOffAward"] != []string{"182001=1", "182002=1", "182003=1"}[i] {
			t.Fatal("display or economics changed", row)
		}
	}
	if rocketSpacesuitDisplayName("原有已翻译名称") != "原有已翻译名称" {
		t.Fatal("translated config overwritten")
	}
	if path := os.Getenv("ROCKET_TEXT_WIRE_OUT"); path != "" {
		b, _ := json.Marshal(rows)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
