package gameplay

import (
	"encoding/json"
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strings"
	"testing"
	"time"
)

func TestChaosTreasureCatalogNativeResourcesAndCap(t *testing.T) {
	e := teamPveTestEngine(t)
	s := &ChaosJourneyExploreState{Serial: 1}
	for i := 0; i < 160; i++ {
		s.Serial = int64(i + 1)
		a := NewAward()
		id, err := e.chaosAwardTreasure(s, a)
		if err != nil || id < 176054 || id > 176069 || len(a.IDs) != 1 || a.IDs[0] != Key(13005, id) || a.Counts[0] != 1 {
			t.Fatal("native treasure award", id, err)
		}
	}
	if len(chaosTreasureInfo(s)) != 16 {
		t.Fatal("not all treasures obtainable")
	}
	for _, row := range explorationCatalog.Buffs {
		id := row.N("itemId")
		if s.Buffs[id] != 10 || row.N("id") != id || row.N("rate") <= 0 || e.Config.Get("ChaosJourneyZhaoBao", id) == nil || e.Config.Get("Item", id).N("type") != 72 {
			t.Fatal("invalid native treasure", id)
		}
	}
	a := NewAward()
	if id, err := e.chaosAwardTreasure(s, a); err != nil || id != 0 || len(a.IDs) != 0 {
		t.Fatal("treasure cap", id, err)
	}
	s.Buffs[176054] = -1
	if _, err := e.chaosAwardTreasure(s, NewAward()); err == nil {
		t.Fatal("invalid stored quantity accepted")
	}
}

func TestChaosTreasureDurableAcquisitionPowerAndPeriod(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+2*86400, 0)
	e.Now = func() time.Time { return now }
	r := teamPveTestRole(t, e, 991, "chaos-treasure")
	r.Set(Key(2004, 8022), 1)
	r.Set(Key(1024, 1), 102001)
	r.Set(Key(13005, 176052), 2)
	base, err := e.chaosPVEPower(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"enter", "explore", "executeEvent"} {
		out, er := e.ChaosJourneyExplore(r, op, 818, 1, 0, map[string]int64{"executeEvent": 1}[op])
		if er != nil {
			t.Fatal(op, er)
		}
		if op == "executeEvent" {
			info := out.(map[string]any)["playerInfo"].(map[string]any)
			if len(info["buffInfoList"].([]any)) != 1 {
				t.Fatal("missing native ownership")
			}
		}
	}
	if _, err = e.ChaosJourneyExplore(r, "executeEvent", 818, 1, 0, 1); !IsRefusal(err) {
		t.Fatal("duplicate cave reward", err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, err = store.Transaction(r.Account, func() *storage.Role { return r }, func(saved *storage.Role) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	restored, err := store.LoadOrCreate(r.Account, func() *storage.Role { return &storage.Role{} })
	if err != nil {
		t.Fatal(err)
	}
	state, err := readPrivate[*ChaosJourneyExploreState](restored, chaosJourneyStateKey)
	if err != nil || state.Buffs[176054] != 1 {
		t.Fatal("treasure not persisted", err)
	}
	power, err := e.chaosPVEPower(restored)
	want := base * (1000 + explorationCatalog.Buffs[0].N("rate")) / 1000
	if err != nil || power != want || power <= base {
		t.Fatal("combat power differs from native rate", base, power, want, err)
	}
	if _, err = e.chaosTreasurePower(restored, math.MaxInt64); err == nil {
		t.Fatal("power overflow accepted")
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.ChaosJourneyExplore(restored, "enter", 818, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	power, err = e.chaosPVEPower(restored)
	if err != nil || power != base {
		t.Fatal("expired activity buff retained", power, err)
	}
}

func TestExplorationPreviewsUseCatalog(t *testing.T) {
	e := teamPveTestEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 8022), 1)
	out, err := e.ChaosJourneyDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	detail := out.(map[string]any)["detailConfig"].(map[string]any)
	var unique map[string][]gameconfig.Row
	if err = json.Unmarshal([]byte(detail["uniqueConfig"].(string)), &unique); err != nil {
		t.Fatal(err)
	}
	if len(unique["t_s_activity_chaos_buff"]) != 16 || len(unique["t_s_activity_chaos_city"]) != 10 || len(unique["t_s_activity_chaos_region"]) != 7 || len(unique["t_s_activity_chaos_event"]) != 21 {
		t.Fatal("incomplete native custom config")
	}
	for _, row := range unique["t_s_activity_chaos_event"] {
		if row.N("eventType") == 4 {
			for _, buff := range explorationCatalog.Buffs {
				if !strings.Contains(fmt.Sprint(row["reward"]), fmt.Sprintf("%d=1,1", buff.N("itemId"))) {
					t.Fatal("preview omits obtainable treasure")
				}
			}
		}
	}
	horse, err := e.HorseActivityDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	params := horse.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["paramConfig"].([]any)
	values := map[string]string{}
	for _, raw := range params {
		v := raw.(map[string]any)
		values[v["param"].(string)] = v["value"].(string)
	}
	for i, n := range specialActivities.HorseEventRewards {
		if strings.Split(values["HORSEGO_ACT_REWARD"], "|")[i] != fmt.Sprintf("168001=%d", n) || strings.Split(values["HORSE_EXP"], "|")[i] != fmt.Sprint(n) {
			t.Fatal("horse preview award divergence")
		}
	}
	for _, key := range []string{"JoyLife", "JoyCivil", "JoySky", "Chaos"} {
		if len(explorationCatalog.Parameters[key]) < 20 {
			t.Fatal("incomplete parameter catalog", key)
		}
	}
}
