package gameplay

import (
	"encoding/json"
	"os"
	"shiguang/pkg/gameconfig"
	"testing"
)

func TestLycheeCapacityFromOriginalSelectionWindows(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	list := e.LycheeBackendConfigs()
	if len(cfg.Constants.A("LYCHEE_SELECT_TIME")) != 6 || len(list) != 9 || list[0].(map[string]any)["value"] != "1:6" {
		t.Fatal("actual configured selection capacity", list)
	}
	if p := os.Getenv("SHIGUANG_LYCHEE_CONFIG_FIXTURE"); p != "" {
		raw, er := json.MarshalIndent(list, "", "  ")
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
