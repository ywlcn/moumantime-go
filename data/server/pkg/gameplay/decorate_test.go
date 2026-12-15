package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLeaderSexPairedAppearancesAndUnisex(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	for _, figure := range cfg.Tables["LeaderFigure"] {
		if figure.N("sex") == 0 {
			continue
		}
		sex, age := figure.N("sex"), figure.N("param")
		head := int64(0)
		for _, h := range cfg.Tables["LeaderHead"] {
			if h.N("sex") == sex && h.N("need") == 1 && h.N("param") == age {
				head = h.N("tid")
				break
			}
		}
		if head == 0 {
			t.Fatal("paired head missing")
		}
		r := &storage.Role{Attributes: map[string]any{}}
		for k, v := range map[int64]int64{9003: sex, 1007: age, 3003: figure.N("tid"), 4003: head, 5003: 101, Key(13005, 101000): 123} {
			r.Set(k, v)
		}
		before := map[string]any{}
		for k, v := range r.Attributes {
			before[k] = v
		}
		if err := e.ChangeLeaderSex(r); err != nil {
			t.Fatal(err)
		}
		if Get(r, 9003) != 3-sex || cfg.Get("LeaderHead", Get(r, 4003)).N("param") != age || cfg.Get("LeaderFigure", Get(r, 3003)).N("sex") != 3-sex {
			t.Fatal("wrong pair")
		}
		if err := e.ChangeLeaderSex(r); err != nil || !reflect.DeepEqual(before, r.Attributes) {
			t.Fatal("round trip changed other state", err)
		}
	}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(9003, 1)
	for _, spec := range []struct {
		table string
		field int64
	}{{"LeaderHead", 4003}, {"LeaderFigure", 3003}} {
		for _, row := range cfg.Tables[spec.table] {
			if row.N("sex") == 0 {
				r.Set(spec.field, row.N("tid"))
				break
			}
		}
	}
	head, figure := Get(r, 4003), Get(r, 3003)
	if err := e.ChangeLeaderSex(r); err != nil || Get(r, 4003) != head || Get(r, 3003) != figure {
		t.Fatal("unisex replaced", err)
	}
	r.Set(9003, 0)
	if !IsRefusal(e.ChangeLeaderSex(r)) {
		t.Fatal("invalid sex accepted")
	}
}

func TestDecorationOriginalOwnershipRules(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg, Now: func() time.Time { return time.Unix(2000000000, 0) }}
	for _, tc := range []struct {
		table, op     string
		field, expiry int64
	}{
		{"LeaderHead", "useHead", 4003, 21003}, {"LeaderBorder", "useBorder", 5003, 22003}, {"LeaderBubble", "useBubble", 8003, 23003}, {"LeaderBadge", "useBadge", 10003, 29003}, {"LeaderTitle", "useTitle", 6003, 12003},
	} {
		for _, row := range cfg.Tables[tc.table] {
			r := &storage.Role{Attributes: map[string]any{}}
			id, param := row.N("tid"), row.N("param")
			r.Set(9003, row.N("sex"))
			switch row.N("need") {
			case 0:
				r.Set(Key(tc.expiry, id), e.Sec()-1)
				if !IsRefusal(e.UseDecoration(r, tc.op, id)) {
					t.Fatal("expired decoration accepted", tc.table, id)
				}
				r.Set(Key(tc.expiry, id), -1)
			case 1:
				r.Set(1007, param)
			case 2:
				r.Set(Key(1022, param), 1)
			case 3:
				r.Set(Key(1023, param), 1)
			case 4:
				figure := cfg.Get("LeaderFigure", param)
				if figure == nil {
					t.Fatal("missing figure", id)
				}
				r.Set(1007, figure.N("param"))
				r.Set(Key(20003, param), e.Sec()+1)
				for _, raw := range figure.A("item") {
					r.Set(Key(34003, gameconfig.Number(raw)), 100)
				}
				for _, raw := range cfg.Get("LeaderFigure", figure.N("belongTo")).A("item") {
					r.Set(Key(34003, gameconfig.Number(raw)), 100)
				}
			case 5:
				skin := cfg.Get("GiantSkin", param)
				if skin == nil {
					t.Fatal("missing giant skin", id)
				}
				r.Set(Key(27022, skin.N("giant")), skin.N("effect_giant"))
				r.Set(Key(18022, param), 1)
			case 6:
				r.Set(Key(13005, param), 1)
			case 7:
				r.Set(Key(4023, param), 1)
			default:
				t.Fatal("unhandled decoration condition", tc.table, id)
			}
			if err := e.UseDecoration(r, tc.op, id); err != nil {
				t.Fatal(tc.table, id, err)
			}
			if Get(r, tc.field) != id {
				t.Fatal("decoration field missing", tc.op, id)
			}
			if err := e.UseDecoration(r, tc.op, id); err != nil {
				t.Fatal("decoration replay", err)
			}
		}
	}
}
