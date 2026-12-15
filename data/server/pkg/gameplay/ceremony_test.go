package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestCeremonyRoomsProtectionSettlementAndReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	initial := func(account string, id, level int64) func() *storage.Role {
		return func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(5001, level)
			r.Set(Key(2004, 168), true)
			r.Set(Key(13005, 110196), 3)
			return r
		}
	}
	init := map[string]func() *storage.Role{"owner": initial("owner", 101, 47), "guest": initial("guest", 102, 47), "challenger": initial("challenger", 103, 56), "shared": func() *storage.Role {
		return &storage.Role{ID: 9000000000004, Account: "shared", Attributes: map[string]any{}}
	}}
	call := func(account, op string, args map[string]any, wantOK bool) any {
		t.Helper()
		var out any
		_, err := s.TransactionMany(map[string]func() *storage.Role{"shared": init["shared"], account: init[account]}, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.CeremonyCommand(rs["shared"], rs[account], op, args)
			return err
		})
		if (err == nil) != wantOK {
			t.Fatalf("%s %s err=%v", account, op, err)
		}
		return out
	}
	load := func(account string) *storage.Role {
		t.Helper()
		r, err := s.LoadOrCreate(account, init[account])
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	room := call("owner", "start", map[string]any{"itemCount": int64(1)}, true).(map[string]any)["roomId"].(int64)
	call("owner", "start", map[string]any{"itemCount": int64(1)}, false)
	if Get(load("owner"), Key(13005, 110196)) != 2 {
		t.Fatal("refused second ceremony spent a ticket")
	}
	list := call("guest", "getRoomList", map[string]any{"getMyCeremony": true}, true).(map[string]any)["roomInfos"].([]any)
	if len(list) != 1 {
		t.Fatal("default list omitted another owner's ceremony")
	}
	join := map[string]any{"roomId": room, "index": int64(2), "targetId": int64(0)}
	call("guest", "join", join, true)
	call("guest", "join", join, false)
	protected := call("challenger", "join", map[string]any{"roomId": room, "index": int64(2), "targetId": int64(102)}, true).(map[string]any)
	if protected["protect"] != true {
		t.Fatal("new seat was not protected")
	}
	now = now.Add(31 * time.Minute)
	win := call("challenger", "join", map[string]any{"roomId": room, "index": int64(2), "targetId": int64(102)}, true).(map[string]any)
	if win["win"] != true || win["type"] != int64(1) {
		t.Fatal("higher era challenge", win)
	}
	call("guest", "join", join, false) // Stale empty-seat requests must not replace a new occupant.
	records := call("guest", "getDefendRecord", nil, true).([]CeremonyRecord)
	if len(records) != 1 || records[0].Time != now.UnixMilli() || records[0].Type != 1 {
		t.Fatal("defense record time/type", records)
	}
	dynamic := call("owner", "getRecord", map[string]any{"roomId": room}, true).([]CeremonyRecord)
	if dynamic[0].Time != now.Unix() || dynamic[0].TargetID != 102 {
		t.Fatal("dynamic record units/target", dynamic)
	}
	call("guest", "settle", nil, true)
	call("guest", "settle", nil, true)
	if Get(load("guest"), Key(13005, 110197)) != 31*120 {
		t.Fatal("kicked guest earnings or duplicate credit")
	}
	now = now.Add(29 * time.Minute)
	call("owner", "settle", nil, true)
	call("challenger", "settle", nil, true)
	if Get(load("owner"), Key(13005, 110197)) != 60*120*2 || Get(load("challenger"), Key(13005, 110197)) != 29*120 {
		t.Fatal("owner/guest duration earnings")
	}
	if Get(load("owner"), Key(11109, room)) != 0 || Get(load("owner"), 4109) != 0 {
		t.Fatal("finished room projected as active")
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call("owner", "settle", nil, true)
	if Get(load("owner"), Key(13005, 110197)) != 14400 {
		t.Fatal("reopen duplicated settlement")
	}
	for i := 0; i < 3; i++ {
		call("guest", "gainAdAward", nil, true)
	}
	call("guest", "gainAdAward", nil, false)
	now = now.Add(24 * time.Hour)
	call("guest", "gainAdAward", nil, true)
	now = time.Date(2026, 10, 23, 1, 59, 59, 0, time.UTC)
	call("owner", "start", map[string]any{"itemCount": int64(1)}, false)
	if Get(load("owner"), Key(13005, 110196)) != 2 {
		t.Fatal("closed-hours refusal spent a ticket")
	}
}

func TestCeremonyDrawCostAndConfiguredRewards(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(13005, 110197), 2000000)
	out, err := e.CeremonyDraw(r)
	if err != nil {
		t.Fatal(err)
	}
	ids := out.([]int64)
	if len(ids) != 1 || cfg.Get("CeremonyDraw", ids[0]) == nil || Get(r, Key(13005, 110197)) != 1995000 || Get(r, 7109) != 1 {
		t.Fatal("initial discounted prayer")
	}
	r.Set(6109, true)
	if _, err = e.CeremonyDraw(r); !IsRefusal(err) || Get(r, Key(13005, 110197)) != 1995000 {
		t.Fatal("locked ten prayer must refuse without spending", err)
	}
	r.Set(7109, 20)
	out, err = e.CeremonyDraw(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.([]int64)) != 10 || Get(r, 7109) != 30 || Get(r, Key(13005, 110197)) != 995000 {
		t.Fatal("ten prayer cost/count")
	}
	if v, err := e.Value(r, []any{int64(88), []any{}}); err != nil || v != 30 {
		t.Fatal("prayer condition counter", v, err)
	}
}

func TestCeremonyEqualEraUsesPersistedBattleSnapshot(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 21, 4, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Attributes: map[string]any{}}
	roles := []*storage.Role{}
	for i := 0; i < 3; i++ {
		r := &storage.Role{ID: int64(i + 1001), Attributes: map[string]any{}}
		r.Set(5001, 47)
		r.Set(Key(2004, 168), true)
		r.Set(Key(13005, 110196), 1)
		r.Set(Key(1022, 102001), true)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(10022, 102001), 100)
		r.Set(Key(11022, 102001), 1000)
		roles = append(roles, r)
	}
	roles[2].Set(Key(10022, 102001), 10000000)
	roles[2].Set(Key(11022, 102001), 100000000)
	start, err := e.CeremonyCommand(shared, roles[0], "start", map[string]any{"itemCount": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	id := start.(map[string]any)["roomId"].(int64)
	if _, err = e.CeremonyCommand(shared, roles[1], "join", map[string]any{"roomId": id, "index": int64(2), "targetId": int64(0)}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(31 * time.Minute)
	out, err := e.CeremonyCommand(shared, roles[2], "join", map[string]any{"roomId": id, "index": int64(2), "targetId": roles[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	v := out.(map[string]any)
	if v["win"] != true || v["type"] != int64(2) || v["fightReport"] == nil {
		t.Fatal("equal-era battle path", v)
	}
	for i, kind := range []int64{132, 131} {
		v, err := e.Value(roles[i], []any{kind, []any{}})
		if err != nil || v != 1 {
			t.Fatal("ceremony progress condition", kind, v, err)
		}
	}
}
