package game_test

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

// A queued snapshot must be rebuilt when consumed: another window can dissolve
// and recreate the party before the peer's next heartbeat drains its queue.
func TestTeamPveLobbyRootDrainUsesCurrentMembershipIncludingDissolve(t *testing.T) {
	var store *storage.Store
	var err error
	if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
		store, err = storage.OpenConfig(path)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	day := (now + 28800) / 86400
	now = (day-(day+3)%7)*86400 - 28800 + 11*3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	nonce := time.Now().UnixNano()
	account := fmt.Sprintf("team-pve-root-sync-%d", nonce)
	id := nonce%1000000000 + 1000
	var leader int64
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 601 {
			leader = row.N("tid")
			break
		}
	}
	if leader == 0 {
		t.Fatal("missing eligible original leader configuration")
	}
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
	ctx := &message.Context{Store: store, Initialize: user.Initial, Engine: e}
	reg := game.New(ctx).Registry
	a := &message.Session{Account: account, RoleID: id, Authenticated: true}
	b := &message.Session{Account: account, RoleID: id, Authenticated: true}
	call := func(s *message.Session, op string, data any) *gameplay.TeamPveTeam {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 47, Module: "teamPve", Operation: op, Data: data})
		if err != nil || out.Response.Code != nil {
			t.Fatalf("%s refused: %+v %v", op, out.Response, err)
		}
		if obj, ok := out.Response.Data.(map[string]any); ok {
			team, _ := obj["team"].(*gameplay.TeamPveTeam)
			return team
		}
		return nil
	}
	first := call(a, "teamCreate", map[string]any{"teamName": "先建队"})
	if first == nil {
		t.Fatal("creation omitted team")
	}
	// B has not consumed A's creation notification. Its newer commands change
	// the committed party while the old snapshot remains in B's notification log.
	call(b, "teamDissolve", nil)
	second := call(b, "teamCreate", map[string]any{"teamName": "后建队"})
	if second == nil || second.TeamID == first.TeamID {
		t.Fatal("recreation did not create a new actual party")
	}
	assertDrain := func(s *message.Session, wantID int64) {
		t.Helper()
		count := 0
		for _, push := range ctx.Drain(s) {
			if push.OpCode != 601551 {
				continue
			}
			count++
			notice, ok := push.Data.(*gameplay.TeamPveLobbyPush)
			if !ok {
				t.Fatalf("team notification has wrong data type: %T", push.Data)
			}
			if wantID == 0 {
				if notice.Team != nil {
					t.Fatalf("delayed snapshot resurrected dissolved team: %+v", notice.Team)
				}
				raw, err := json.Marshal(notice)
				if err != nil {
					t.Fatal(err)
				}
				var wire map[string]any
				if err := json.Unmarshal(raw, &wire); err != nil {
					t.Fatal(err)
				}
				if team, exists := wire["team"]; !exists || team != nil || wire["World"] != nil || wire["world"] != nil {
					t.Fatalf("original consumer requires explicit team:null without private world: %s", raw)
				}
			} else if notice.Team == nil || notice.Team.TeamID != wantID {
				t.Fatalf("delayed snapshot rolled membership back: got %+v want %d", notice.Team, wantID)
			}
		}
		if count != 1 {
			t.Fatalf("expected one current team snapshot per drain, got %d", count)
		}
		if len(ctx.Drain(s)) != 0 {
			t.Fatal("same window received duplicate drained event")
		}
	}
	assertDrain(b, second.TeamID)
	// A keeps both old and newer team notifications queued until dissolution.
	call(b, "teamDissolve", nil)
	assertDrain(a, 0)
	assertDrain(b, 0)
	if len(ctx.Drain(&message.Session{Account: account + "-other", Authenticated: true})) != 0 {
		t.Fatal("different account received party notifications")
	}
}
