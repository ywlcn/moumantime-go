package game_test

import (
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sync"
	"testing"
	"time"
)

// Original MAstrology._initData writes both preferences at login. A refusal
// rejects the coalesced dirty snapshot, losing other settings in that batch.
func TestAstrologyLoginPreferencesAtomicConcurrentAndReopen(t *testing.T) {
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
			s, err = storage.OpenConfig(config)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("astrology-settings-%d", time.Now().UnixNano())
	initial := func() *storage.Role { return user.Initial(account) }
	role, err := store.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	engine := &gameplay.Engine{Config: cfg}
	if err := engine.MapState(role, 99, 4); err == nil {
		t.Fatal("early age retired tutorial without satisfying the age gate")
	}
	_, err = store.Transaction(account, initial, func(r *storage.Role) error { r.Set(1007, 13); r.Set(5001, 1751); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: store, Initialize: user.Initial, Engine: engine}).Registry
	call := func(data []any) bool {
		out, err := reg.Dispatch(&message.Session{Account: account, RoleID: role.ID, Authenticated: true}, proto.Request{Sequence: 51, Module: "role", Operation: "updateDt", Data: data})
		return err == nil && out.Response.Code == nil
	}
	if !call([]any{"9320", int64(1), "11320", int64(1), "5010", int64(1)}) {
		t.Fatal("original login defaults refused")
	}
	migration := []any{}
	for id := int64(99); id <= 106; id++ {
		migration = append(migration, gameplay.Key(6010, id), int64(4))
	}
	if !call(migration) {
		t.Fatal("original advanced-age tutorial retirement refused")
	}
	if !call([]any{gameplay.Key(13007, 13), true}) {
		t.Fatal("current age animation acknowledgement refused")
	}
	if call([]any{gameplay.Key(13007, 999), true}) {
		t.Fatal("unknown age acknowledgement accepted")
	}
	box := cfg.Tables["RuneBox"][0].N("tid")
	viewTime := engine.Sec()
	featureKey := gameplay.Key(14161, 1)
	if !call([]any{int64(4161), viewTime, featureKey, true}) {
		t.Fatal("assistant page acknowledgement refused")
	}
	for _, bad := range [][]any{
		{featureKey, false, gameplay.Key(14161, 999999), true},
		{featureKey, false, int64(14161), true},
		{featureKey, false, gameplay.Key(14161, 2), int64(2)},
	} {
		if call(bad) {
			t.Fatal("invalid assistant feature acknowledgement accepted")
		}
	}
	for _, bad := range []any{viewTime - 3600, viewTime + 3600, true} {
		if call([]any{int64(4161), bad}) {
			t.Fatal("invalid assistant page time accepted")
		}
	}
	if call([]any{gameplay.Key(4161, 1), viewTime}) {
		t.Fatal("indexed assistant page time accepted")
	}
	if !call([]any{int64(3116), box, int64(4116), false, int64(5161), true}) {
		t.Fatal("original rune and assistant notification preferences refused")
	}
	if call([]any{int64(3116), int64(9999999)}) || call([]any{int64(5161), int64(2)}) {
		t.Fatal("invalid notification preference accepted")
	}
	if !call([]any{int64(5319), true}) || call([]any{int64(5319), false, gameplay.Key(5319, 1), true}) || call([]any{int64(5319), int64(2)}) {
		t.Fatal("sage divine preference validation failed")
	}
	var wg sync.WaitGroup
	results := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- call([]any{int64(9320), int64(5), int64(11320), int64(100)}) }()
	}
	wg.Wait()
	close(results)
	for ok := range results {
		if !ok {
			t.Fatal("valid concurrent preference refused")
		}
	}
	for _, bad := range []any{int64(0), int64(2), int64(101), true} {
		if call([]any{int64(9320), int64(1), int64(11320), bad}) {
			t.Fatalf("accepted invalid count %v", bad)
		}
	}
	if call([]any{int64(9320), int64(1), int64(109320), int64(5)}) {
		t.Fatal("accepted fabricated indexed preference")
	}
	before, err := store.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	base := gameplay.Get(before, gameplay.Key(13005, 100027))
	awards := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := reg.Dispatch(&message.Session{Account: account, RoleID: role.ID, Authenticated: true}, proto.Request{Sequence: 61, Module: "mapEvent", Operation: "gainAward", Data: map[string]any{"tid": int64(104)}})
			awards <- err == nil && out.Response.Code == nil
		}()
	}
	wg.Wait()
	close(awards)
	for ok := range awards {
		if !ok {
			t.Fatal("tutorial catch-up award refused")
		}
	}
	// Original MRift derives the guide flag on the client on an open weekday.
	engine.Now = func() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }
	guides := make(chan bool, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := reg.Dispatch(&message.Session{Account: account, RoleID: role.ID, Authenticated: true}, proto.Request{Sequence: 62, Module: "task", Operation: "finishGuide", Data: map[string]any{"guides": []any{int64(5156)}}})
			guides <- err == nil && out.Response.Code == nil
		}()
	}
	wg.Wait()
	close(guides)
	for ok := range guides {
		if !ok {
			t.Fatal("native rift guide refused")
		}
	}
	peer := open()
	defer peer.Close()
	saved, err := peer.LoadOrCreate(account, initial)
	if err != nil {
		t.Fatal(err)
	}
	if gameplay.Get(saved, 9320) != 5 || gameplay.Get(saved, 11320) != 100 || gameplay.Get(saved, 5010) != 1 {
		t.Fatal("preferences lost or refused batch partially committed")
	}
	if gameplay.Get(saved, 6320) != 0 || gameplay.Get(saved, 8320) != 0 {
		t.Fatal("preferences changed draw authority")
	}
	if gameplay.Get(saved, 4161) < viewTime || gameplay.Get(saved, 4161) > viewTime+300 || gameplay.Get(saved, 2161) != 0 {
		t.Fatal("assistant page time lost or granted trial entitlement")
	}
	if gameplay.Get(saved, featureKey) != 1 || gameplay.Get(saved, gameplay.Key(3161, 1)) != 0 {
		t.Fatal("assistant viewed flag lost, partially rolled back, or enabled execution")
	}
	if gameplay.Get(saved, 5319) != 1 || gameplay.Get(saved, 6319) != 0 || gameplay.Get(saved, 3319) != 0 {
		t.Fatal("sage preference lost or granted draws or active paid round")
	}
	if gameplay.Get(saved, gameplay.Key(11010, 5156)) != 1 || gameplay.Get(saved, 10073) != 0 {
		t.Fatal("rift guide did not persist or granted battle progress")
	}
	if gameplay.Get(saved, gameplay.Key(13005, 100027)) != base+1000 || gameplay.Get(saved, gameplay.Key(23010, 104)) != 1 {
		t.Fatal("tutorial catch-up award duplicated or lost")
	}
	for id := int64(99); id <= 106; id++ {
		if gameplay.Get(saved, gameplay.Key(6010, id)) != 4 {
			t.Fatal("tutorial retirement not durable")
		}
	}
	if gameplay.Get(saved, gameplay.Key(2007, 13)) != 0 || gameplay.Get(saved, gameplay.Key(13007, 13)) != 1 {
		t.Fatal("animation acknowledgement changed arrival eligibility or was lost")
	}
}
