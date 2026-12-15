package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestResearchSpeedUpItemTargetsAndBounds(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(1800000000, 0) }}
	for kind, s := range unionAidSchemas {
		r := &storage.Role{ID: 1, Attributes: map[string]any{}}
		id := cfg.Tables[s.table][0].N("tid")
		r.Set(s.tid, id)
		r.Set(s.end, e.Sec()+90)
		r.Set(Key(13005, 110008), 5)
		if _, err := e.UseResearchSpeedUp(r, 110008, 3, []int64{int64(kind)}, nil); err == nil {
			t.Fatal("excess cards accepted")
		}
		if Get(r, Key(13005, 110008)) != 5 {
			t.Fatal("refusal consumed cards")
		}
		value, err := e.UseResearchSpeedUp(r, 110008, 1, []int64{int64(kind)}, nil)
		if err != nil || value != 60 || Get(r, s.end) != e.Sec()+30 {
			t.Fatalf("first reduction: %d %v", value, err)
		}
		value, err = e.UseResearchSpeedUp(r, 110008, 1, []int64{int64(kind)}, nil)
		if err != nil || value != 30 || Get(r, s.end) != e.Sec() {
			t.Fatalf("clamped reduction: %d %v", value, err)
		}
		if _, err := e.UseResearchSpeedUp(r, 110008, 1, []int64{int64(kind)}, nil); err == nil {
			t.Fatal("completed research consumed cards")
		}
		if Get(r, Key(13005, 110008)) != 3 {
			t.Fatal("wrong card balance")
		}
	}
}
