package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestDecorationExpiryBoundaryDefaultsAndReplay(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(2000000000)
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	for _, spec := range []struct {
		table         string
		field, expiry int64
	}{{"LeaderHead", 4003, 21003}, {"LeaderBorder", 5003, 22003}, {"LeaderBubble", 8003, 23003}, {"LeaderBadge", 10003, 29003}, {"LeaderTitle", 6003, 12003}, {"LeaderFigure", 3003, 20003}} {
		for _, row := range cfg.Tables[spec.table] {
			if row.N("need") != 0 {
				continue
			}
			r := &storage.Role{Attributes: map[string]any{}}
			sex := row.N("sex")
			if sex == 0 {
				sex = 1
			}
			r.Set(9003, sex)
			r.Set(1007, 1)
			id := row.N("tid")
			r.Set(spec.field, id)
			r.Set(Key(spec.expiry, id), now)
			e.ExpireDecorations(r)
			if Get(r, spec.field) != id {
				t.Fatal("boundary expired early", spec.table, id)
			}
			r.Set(Key(spec.expiry, id), now-1)
			e.ExpireDecorations(r)
			if Get(r, spec.field) == id || Get(r, Key(spec.expiry, id)) != now-1 {
				t.Fatal("expiry/history", spec.table, id)
			}
			if current := Get(r, spec.field); current != 0 {
				d := cfg.Get(spec.table, current)
				if d.N("need") != 1 || d.N("sex") != 0 && d.N("sex") != sex {
					t.Fatal("invalid fallback", spec.table, id)
				}
			}
			before, _ := json.Marshal(r)
			e.ExpireDecorations(r)
			after, _ := json.Marshal(r)
			if string(before) != string(after) {
				t.Fatal("expiry not idempotent")
			}
			r.Set(spec.field, id)
			r.Set(Key(spec.expiry, id), -1)
			e.ExpireDecorations(r)
			if Get(r, spec.field) != id {
				t.Fatal("permanent expired")
			}
		}
	}
}
