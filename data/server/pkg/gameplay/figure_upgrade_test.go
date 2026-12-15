package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestFigureUpgradeOriginalTokensEffectsAndSeries(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	supported := 0
	for _, figure := range cfg.Tables["LeaderFigure"] {
		for _, raw := range figure.A("item") {
			token := gameconfig.Number(raw)
			r := &storage.Role{Attributes: map[string]any{}}
			if !IsRefusal(e.UpgradeFigure(r, token)) {
				t.Fatal("missing token")
			}
			r.Set(Key(13005, token), 3)
			if cfg.Get("Item", token).N("duration_time") != 0 {
				if !IsRefusal(e.UpgradeFigure(r, token)) || Get(r, Key(13005, token)) != 3 {
					t.Fatal("timed token consumed")
				}
				continue
			}
			supported++
			for lv := int64(1); lv <= 3; lv++ {
				if err := e.UpgradeFigure(r, token); err != nil {
					t.Fatal(figure.N("tid"), err)
				}
				if Get(r, Key(34003, token)) != lv || Get(r, Key(13005, token)) != 3-lv || !e.figureUnlocked(r, figure.N("tid")) {
					t.Fatal("figure state")
				}
				var actual int64
				if err := e.companionEffects(r, func(effect, arg, value int64) error { actual += value; return nil }); err != nil {
					t.Fatal(err)
				}
				var want int64
				for _, skill := range figure.A("skills") {
					v, err := e.SkillValue(gameconfig.Number(skill), lv)
					if err != nil {
						t.Fatal(err)
					}
					want += v
				}
				if actual != want {
					t.Fatal("figure skill does not match original", figure.N("tid"), actual, want)
				}
				for _, stage := range cfg.Tables["LeaderFigure"] {
					if stage.N("need") == 8 && stage.N("belongTo") == figure.N("tid") {
						if e.figureUnlocked(r, stage.N("tid")) != (lv >= stage.N("param")) {
							t.Fatal("series appearance threshold")
						}
					}
				}
			}
			if !IsRefusal(e.UpgradeFigure(r, token)) {
				t.Fatal("exhausted token")
			}
		}
	}
	if supported != 51 {
		t.Fatal("unexpected permanent figure coverage", supported)
	}
}
