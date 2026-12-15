package gameplay

import (
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/serveridentity"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestActivityMainServerIdentityDefaultAndConfigured(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	configured, err := serveridentity.New(77, 9, []int64{77, 88})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		identity      serveridentity.Config
		server, group int64
		servers       []int64
	}{
		{"default", serveridentity.Config{}, 1, 1, []int64{1}},
		{"configured", configured, 77, 9, []int64{77, 88}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &Engine{Config: cfg, Identity: tc.identity, Now: func() time.Time { return time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC) }}
			// A mismatching legacy role attribute must not replace deployment identity
			// in activity main metadata. Participant ownership checks are separate.
			r := &storage.Role{ID: 101, Account: "main-identity", Attributes: map[string]any{}, State: map[string]int64{}}
			r.Set(1061, 123)
			for _, unlock := range []int64{8019, 1005, freeAdUnlock(FreeAdGiftID), freeAdUnlock(FreeAdWatchID)} {
				r.Set(Key(2004, unlock), 1)
			}
			mains := []any{e.genericMain(ActivityDefinition{ID: 863, Type: 161}), e.freeAdMain(FreeAdGiftID), e.freeAdMain(FreeAdWatchID), e.inviteMain(), e.horseActivityMain(), e.bowlMain(), e.JoyLifeMain(), e.JoyLifeCivilMain(), e.SixCampMain(), e.SixCampPeakMain(), e.SkyBattleMain(), e.YanFireMain()}
			for _, id := range []int64{859, 860, 861} {
				mains = append(mains, e.SixCampVariantMain(id))
			}
			mains = append(mains, e.ActivityMain(r)...)
			for _, raw := range mains {
				m, ok := raw.(map[string]any)
				if !ok || gameconfig.Number(m["serverId"]) != tc.server {
					t.Fatalf("main identity mismatch: %+v", raw)
				}
			}
			for _, id := range []int64{InviteActivityID, FreeAdGiftID, FreeAdWatchID} {
				detail, err := e.ActivityDetail(r, id)
				if err != nil {
					t.Fatal(err)
				}
				main := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["mainConfig"].(map[string]any)
				if gameconfig.Number(main["serverId"]) != tc.server {
					t.Fatalf("detail identity %d: %+v", id, main)
				}
			}
			id, _, _ := e.greatWeek()
			out, err := e.Great(r, "enter", id, 0)
			if err != nil {
				t.Fatal(err)
			}
			view := out.(map[string]any)
			if gameconfig.Number(view["group"]) != tc.group || !reflect.DeepEqual(view["serverList"], tc.servers) {
				t.Fatalf("great identity %+v", view)
			}
			view["serverList"].([]int64)[0] = 999
			again, err := e.Great(r, "enter", id, 0)
			if err != nil || !reflect.DeepEqual(again.(map[string]any)["serverList"], tc.servers) {
				t.Fatal("response mutated shared server identity", err)
			}
		})
	}
}
