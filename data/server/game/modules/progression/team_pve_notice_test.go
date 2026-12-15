package progression

import (
	"fmt"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestTeamPveActualMembershipNotices(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var store *storage.Store
	if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
		store, err = storage.OpenConfig(c)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := int64(1800000000)
	day := (now + 28800) / 86400
	now = (day-(day+3)%7)*86400 - 28800 + 11*3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	c := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: c}
	reg := message.NewRegistry()
	nonce := time.Now().UnixNano()
	world := fmt.Sprintf("\x00system/team-notice-%d", nonce)
	m.registerTeamPveLobbyWorld(reg, world)
	var leader int64
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 601 {
			leader = row.N("tid")
			break
		}
	}
	sessions := []*message.Session{}
	for i := int64(0); i < 2; i++ {
		account := fmt.Sprintf("team-notice-%d-%d", nonce, i)
		id := nonce%1000000000 + 1000 + i
		_, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = id
			r.Set(5001, leader)
			r.Set(1061, 1)
			r.Set(5020, now)
			r.Set(gameplay.Key(2004, 6015), 1)
			return e.Sync(r)
		})
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: id, Authenticated: true})
	}
	a, b := sessions[0], sessions[1]
	peerA := *a
	call := func(s *message.Session, op string, args any, want bool) message.Result {
		t.Helper()
		out, er := reg.Dispatch(s, proto.Request{Sequence: 31, Module: "teamPve", Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out, er)
		}
		return out
	}
	clear := func() {
		for _, s := range []*message.Session{a, b, &peerA} {
			c.Drain(s)
		}
	}
	check := func(s *message.Session, kind int, typ, player int64) {
		t.Helper()
		count := 0
		for _, p := range c.Drain(s) {
			if p.OpCode != kind {
				continue
			}
			count++
			data, ok := p.Data.(map[string]any)
			if !ok {
				t.Fatalf("private metadata reached wire: %T", p.Data)
			}
			if kind == 601552 && (gameconfig.Number(data["type"]) != typ || gameconfig.Number(data["playerId"]) != player) {
				t.Fatal("bad team message", data)
			}
			if kind == 601553 && gameconfig.Number(data["captain"]) != player {
				t.Fatal("bad captain", data)
			}
		}
		if count != 1 {
			t.Fatalf("expected one %d notification, got %d", kind, count)
		}
		if len(c.Drain(s)) != 0 {
			t.Fatal("repeated delivery")
		}
	}
	created := call(a, "teamCreate", map[string]any{"teamName": "通知队"}, true)
	id := created.Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam).TeamID
	clear()
	call(b, "teamJoin", map[string]any{"teamId": id}, true)
	check(a, 601552, 4, b.RoleID)
	check(&peerA, 601552, 4, b.RoleID)
	call(a, "teamApplyPermit", map[string]any{"playerId": b.RoleID}, true)
	clear()
	call(a, "teamTransfer", map[string]any{"playerId": b.RoleID}, true)
	check(a, 601553, 0, b.RoleID)
	check(&peerA, 601553, 0, b.RoleID)
	check(b, 601553, 0, b.RoleID)
	before := c.NotificationCursor()
	call(a, "teamKick", map[string]any{"playerId": b.RoleID}, false)
	if c.NotificationCursor() != before {
		t.Fatal("refused kick notified")
	}
	call(b, "teamKick", map[string]any{"playerId": a.RoleID}, true)
	check(a, 601552, 1, a.RoleID)
	check(&peerA, 601552, 1, a.RoleID)
	check(b, 601552, 1, a.RoleID)
	call(a, "teamJoin", map[string]any{"teamId": id}, true)
	call(b, "teamApplyPermit", map[string]any{"playerId": a.RoleID}, true)
	clear()
	call(a, "teamLeave", nil, true)
	check(a, 601552, 2, a.RoleID)
	check(&peerA, 601552, 2, a.RoleID)
	check(b, 601552, 2, a.RoleID)
	call(b, "teamDissolve", nil, true)
	check(b, 601552, 3, b.RoleID)
	// Old dissolution must not clear a replacement party, even after that new
	// party has itself dissolved (the current team ID would be zero both times).
	call(b, "teamCreate", map[string]any{"teamName": "旧队"}, true)
	call(b, "teamDissolve", nil, true)
	call(b, "teamCreate", map[string]any{"teamName": "新队"}, true)
	for _, p := range c.Drain(b) {
		if p.OpCode == 601552 {
			t.Fatal("old dissolution survived rejoin", p)
		}
	}
	call(b, "teamDissolve", nil, true)
	call(b, "teamCreate", map[string]any{"teamName": "再建"}, true)
	call(b, "teamDissolve", nil, true)
	check(b, 601552, 3, b.RoleID)
	if len(c.Drain(&message.Session{Account: "unrelated", RoleID: 99, Authenticated: true})) != 0 {
		t.Fatal("cross-account notification")
	}
}
