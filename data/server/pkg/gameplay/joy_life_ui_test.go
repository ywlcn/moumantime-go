package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeUISettingBounds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	r := &storage.Role{ID: 1, Attributes: map[string]any{"1061": int64(1)}}
	r.Set(Key(2004, 5150), true)
	if len(cfg.Tables["JoyLifeAttr"]) == 0 {
		t.Fatal("missing actual filter config")
	}
	for _, row := range cfg.Tables["JoyLifeAttr"] {
		for _, v := range []int64{0, 1, 999} {
			if err = e.JoyLifeUISetting(r, Key(3180, row.N("tid")), v); err != nil {
				t.Fatal(err)
			}
		}
		for _, v := range []int64{0, 1} {
			if err = e.JoyLifeUISetting(r, Key(2180, row.N("tid")), v); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, base := range []int64{9180, 21180} {
		if err = e.JoyLifeUISetting(r, Key(base, start*1000), 1); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range [][2]int64{{Key(3180, 1), -1}, {Key(3180, 1), 1000}, {Key(3180, 999999), 1}, {Key(2180, 1), 2}, {Key(9180, start*1000), 0}, {Key(21180, (start-86400)*1000), 1}, {Key(17180, start*1000), 1}, {9180, 1}, {Key(13005, 101000), 1}} {
		if !IsRefusal(e.JoyLifeUISetting(r, bad[0], bad[1])) {
			t.Fatal("accepted forbidden key", bad)
		}
	}
	r.Set(Key(2004, 5150), false)
	if !IsRefusal(e.JoyLifeUISetting(r, Key(3180, 1), 1)) {
		t.Fatal("locked preference")
	}
	r.Set(Key(2004, 5150), true)
	now = now.Add(7 * 24 * time.Hour)
	if !IsRefusal(e.JoyLifeUISetting(r, Key(9180, start*1000), 1)) {
		t.Fatal("old period acknowledgement")
	}
}
