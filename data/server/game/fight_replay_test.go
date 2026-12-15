package game_test

import (
	"bytes"
	"encoding/json"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestFightReplayLegacyPersistenceAndOwnerIsolation(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	a := battle.Team{HP: 10000, Attack: 1000, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 100, Level: 1, HP: 10000, MaxHP: 10000}}}
	b := battle.Team{HP: 1000, Attack: 10, Giants: []battle.Giant{{Tid: 102002, Slot: 1, Skill: 900, Level: 1, HP: 1000, MaxHP: 1000}}}
	result, err := battle.Run(cfg, a, b, 7)
	if err != nil {
		t.Fatal(err)
	}
	owner := user.Initial("replay-owner")
	owner.Set(gameplay.Key(2004, 114), 1)
	rows := []map[string]any{{"roleId": owner.ID, "targetId": -1001, "targetRank": 1, "time": int64(1792600000000), "reportId": "", "result": result}}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	owner.Data = map[string]json.RawMessage{"climb:records": raw}
	if _, err = s.LoadOrCreate(owner.Account, func() *storage.Role { return owner }); err != nil {
		t.Fatal(err)
	}
	peer := user.Initial("replay-peer")
	peer.Set(gameplay.Key(2004, 114), 1)
	// Even an accidentally copied record must not expose its previous owner.
	peer.Data = map[string]json.RawMessage{"climb:records": raw}
	if _, err = s.LoadOrCreate(peer.Account, func() *storage.Role { return peer }); err != nil {
		t.Fatal(err)
	}
	list, err := e.ClimbReports(owner)
	if err != nil || len(list) != 1 {
		t.Fatal(err)
	}
	id := list[0]["reportId"].(string)
	if len(id) != 69 {
		t.Fatal("legacy replay ID absent")
	}
	c, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	loaded, err := c.LoadOrCreate(owner.Account, func() *storage.Role { return user.Initial(owner.Account) })
	if err != nil {
		t.Fatal(err)
	}
	list2, err := e.ClimbReports(loaded)
	if err != nil || list2[0]["reportId"] != id {
		t.Fatal("replay ID changed across reopen", err)
	}
	before, _ := json.Marshal(loaded)
	reg := game.New(&message.Context{Store: c, Initialize: user.Initial, Engine: e}).Registry
	call := func(r *storage.Role, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(&message.Session{Account: r.Account, RoleID: r.ID, Authenticated: true}, proto.Request{Sequence: 1, Module: "fightReplay", Operation: "queryReplay", Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("replay response %v %v", out.Response.Code, err)
		}
		return out
	}
	out := call(owner, map[string]any{"uuid": id}, true)
	got := out.Response.Data.(map[string]any)["fightResult"].(battle.Result)
	if got.Report != result.Report || got.Win != result.Win || got.Round != result.Round || got.ReportID != id {
		t.Fatal("replay changed saved combat")
	}
	call(owner, map[string]any{"uuid": id}, true)
	call(peer, map[string]any{"uuid": id}, false)
	for _, bad := range []any{nil, map[string]any{"uuid": 7}, map[string]any{"uuid": ""}, map[string]any{"uuid": id, "roleId": owner.ID}, map[string]any{"uuid": id[:68] + "x"}} {
		call(owner, bad, false)
	}
	after, err := c.LoadOrCreate(owner.Account, func() *storage.Role { return user.Initial(owner.Account) })
	if err != nil {
		t.Fatal(err)
	}
	afterRaw, _ := json.Marshal(after)
	if !bytes.Equal(before, afterRaw) {
		t.Fatal("query changed owner state")
	}
	_, err = c.Transaction(owner.Account, func() *storage.Role { return user.Initial(owner.Account) }, func(p *storage.Role) error { delete(p.Data, "climb:records"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call(owner, map[string]any{"uuid": id}, false)
}
