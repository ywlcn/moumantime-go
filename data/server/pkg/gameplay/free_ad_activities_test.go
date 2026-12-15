package gameplay

import (
	"strconv"
	"testing"
	"time"

	"shiguang/pkg/storage"
)

func TestFreeAdGiftClientCountdown(t *testing.T) {
	now := int64(1792617600)
	e := &Engine{Now: func() time.Time { return time.Unix(now, 0) }}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 1054), 1)
	data, err := e.FreeAdDetail(r, FreeAdGiftID)
	if err != nil {
		t.Fatal(err)
	}
	detail := data.(map[string]any)["detailConfig"].(map[string]any)
	if detail["md5"] == "local-free-ad-v1" {
		t.Fatal("stale client config version")
	}
	common := detail["commonConfig"].(map[string]any)
	params := map[string]int64{}
	for _, raw := range common["paramConfig"].([]any) {
		p := raw.(map[string]any)
		v, err := strconv.ParseInt(p["value"].(string), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		params[p["param"].(string)] = v
	}
	trigger, ok := params["triggerTime"]
	if !ok || trigger != 0 || params["duration"] != 86400 {
		t.Fatalf("missing/invalid client countdown parameters: %v", params)
	}
	// Exact client's min(trigger+duration, next UTC+8 midnight) expression.
	for _, sec := range []int64{now, now + 86399, now + 86400} {
		end := min(sec+params["duration"], ((sec+28800)/86400+1)*86400-28800)
		if end-sec <= 0 || end-sec > 86400 {
			t.Fatalf("invalid countdown at %d: %d", sec, end-sec)
		}
	}
}
