package progression

import (
	"encoding/base64"
	"encoding/json"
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

	"github.com/vmihailenco/msgpack/v5"
)

func TestTeamPveLobbyRoutesNotificationsOriginalWireAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	day := (now + 28800) / 86400
	week := (day-(day+3)%7)*86400 - 28800
	now = week + 11*3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); file != "" {
			s, err = storage.OpenConfig(file)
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
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	nonce := time.Now().UnixNano()
	world := fmt.Sprintf("\x00system/team-pve-wire-%d", nonce)
	m.registerTeamPveLobbyWorld(reg, world)
	accounts := []string{fmt.Sprintf("team-pve-wire-%d-a", nonce), fmt.Sprintf("team-pve-wire-%d-b", nonce)}
	ids := []int64{nonce%1000000000 + 1000, nonce%1000000000 + 1001}
	level := int64(0)
	for _, row := range cfg.Tables["Leader"] {
		if row.N("leader_age") == 601 {
			level = row.N("tid")
			break
		}
	}
	if level == 0 {
		t.Fatal("eligible leader level unavailable")
	}
	for i, account := range accounts {
		_, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = ids[i]
			r.Set(5001, level)
			r.Set(1061, 1)
			r.Set(5020, now)
			r.Set(gameplay.Key(2004, 6015), 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			return e.Sync(r)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sessions := []*message.Session{{Account: accounts[0], RoleID: ids[0], Authenticated: true}, {Account: accounts[0], RoleID: ids[0], Authenticated: true}, {Account: accounts[1], RoleID: ids[1], Authenticated: true}}
	wires := map[string]string{}
	call := func(key, op string, session *message.Session, args any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(session, proto.Request{Sequence: 61, Module: "teamPve", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s %+v %v", op, out, err)
		}
		if want {
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[key] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	call("difficultyConfig", "difficultyConfig", sessions[0], nil, true)
	call("difficulty", "difficulty", sessions[0], nil, true)
	created := call("create", "teamCreate", sessions[0], map[string]any{"teamName": "真人测试队"}, true)
	teamID := created.Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam).TeamID
	call("list", "teamList", sessions[2], nil, true)
	call("filter", "teamFilter", sessions[2], map[string]any{"teamId": teamID, "serverId": 1}, true)
	call("query", "teamQuery", sessions[2], map[string]any{"teamId": teamID}, true)
	call("apply", "teamJoin", sessions[2], map[string]any{"teamId": teamID}, true)
	call("applications", "teamApplyList", sessions[0], nil, true)
	call("nonCaptainPermit", "teamApplyPermit", sessions[2], map[string]any{"playerId": ids[1]}, false)
	call("permit", "teamApplyPermit", sessions[0], map[string]any{"playerId": ids[1]}, true)
	giants := make([]any, 25)
	for i := range giants {
		giants[i] = map[string]any{"playerId": int64(0), "tid": int64(0)}
	}
	giants[0] = map[string]any{"playerId": ids[0], "tid": int64(102001), "power": int64(9007199254740991), "hp": int64(9007199254740991)}
	giants[1] = map[string]any{"playerId": ids[1], "tid": int64(102001), "level": int64(999999)}
	pets, ploys := make([]any, 3), make([]any, 3)
	for i := range pets {
		pets[i] = map[string]any{"playerId": int64(0), "petTid": int64(0)}
		ploys[i] = map[string]any{"playerId": int64(0), "ployTid": int64(0)}
	}
	formationArgs := map[string]any{"giantList": giants, "petList": pets, "ployList": ploys, "carTid": int64(0)}
	call("nonCaptainEmbattle", "embattle", sessions[2], formationArgs, false)
	call("embattle", "embattle", sessions[0], formationArgs, true)
	selected := call("myFormation", "teamMy", sessions[0], nil, true).Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam).FightTeam
	if selected == nil || len(selected.GiantList) != 25 || selected.GiantList[0].Power == 9007199254740991 || selected.GiantList[1].Level != 1 || selected.Power <= 0 {
		t.Fatal("embattle trusted client display statistics", selected)
	}
	formationReopen := open()
	reopenedShared, err := formationReopen.LoadOrCreate(world, func() *storage.Role { return teamPveLobbyInitial(world) })
	if err != nil {
		t.Fatal(err)
	}
	reopenedActor, err := formationReopen.LoadOrCreate(accounts[0], func() *storage.Role { return user.Initial(accounts[0]) })
	if err != nil {
		t.Fatal(err)
	}
	reopenedView, err := e.TeamPveLobbyView(reopenedShared, reopenedActor)
	if err != nil || reopenedView == nil || reopenedView.FightTeam == nil || reopenedView.FightTeam.GiantList[1].PlayerID != ids[1] || reopenedView.FightTeam.GiantList[0].Power != selected.GiantList[0].Power {
		t.Fatal("actual selected party did not survive storage reopen", err)
	}
	formationReopen.Close()
	call("myA", "teamMy", sessions[0], nil, true)
	call("myB", "teamMy", sessions[2], nil, true)
	call("ready", "teamReady", sessions[2], nil, true)
	call("unready", "teamUnready", sessions[2], nil, true)
	call("autoReady", "teamAutoReady", sessions[2], nil, true)
	// Both account-A sessions independently receive all notifications.
	drain := func(key string, s *message.Session) {
		t.Helper()
		out := ctx.Drain(s)
		count := 0
		for _, p := range out {
			if p.OpCode == 601551 {
				count++
				notice, ok := p.Data.(*gameplay.TeamPveLobbyPush)
				if !ok || notice.World != world {
					t.Fatal("missing private world metadata")
				}
				b, err := msgpack.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				wires[fmt.Sprintf("%s-%d", key, count)] = base64.StdEncoding.EncodeToString(b)
			}
		}
		if count < 1 {
			t.Fatal("window consumed another window's team notifications")
		}
	}
	drain("peerA1", sessions[0])
	drain("peerA2", sessions[1])
	call("transfer", "teamTransfer", sessions[0], map[string]any{"playerId": ids[1]}, true)
	call("oldCaptainKick", "teamKick", sessions[0], map[string]any{"playerId": ids[1]}, false)
	call("kick", "teamKick", sessions[2], map[string]any{"playerId": ids[0]}, true)
	drain("kickedA1", sessions[0])
	drain("kickedA2", sessions[1])
	call("dissolve", "teamDissolve", sessions[2], nil, true)
	call("emptyA", "teamMy", sessions[0], nil, true)
	call("emptyB", "teamMy", sessions[2], nil, true)
	call("badFields", "teamCreate", sessions[0], map[string]any{"teamName": "a", "ignored": 1}, false)
	// Delayed snapshot reconstruction must follow current membership after leave
	// or moving to a newly created team, rather than replaying the old party.
	queued := &gameplay.TeamPveLobbyPush{World: world, Team: created.Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam)}
	shared, err := store.LoadOrCreate(world, func() *storage.Role { return teamPveLobbyInitial(world) })
	if err != nil {
		t.Fatal(err)
	}
	actor, err := store.LoadOrCreate(accounts[0], func() *storage.Role { return user.Initial(accounts[0]) })
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := e.RefreshTeamPveLobbyPush(actor, shared, queued)
	if err != nil || fresh.Team != nil {
		t.Fatal("delayed snapshot resurrected kicked membership", fresh, err)
	}
	latest := call("createAgain", "teamCreate", sessions[0], map[string]any{"teamName": "新队"}, true)
	newID := latest.Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam).TeamID
	shared, err = store.LoadOrCreate(world, func() *storage.Role { return teamPveLobbyInitial(world) })
	if err != nil {
		t.Fatal(err)
	}
	actor, err = store.LoadOrCreate(accounts[0], func() *storage.Role { return user.Initial(accounts[0]) })
	if err != nil {
		t.Fatal(err)
	}
	fresh, err = e.RefreshTeamPveLobbyPush(actor, shared, queued)
	if err != nil || fresh.Team == nil || fresh.Team.TeamID != newID || newID == teamID {
		t.Fatal("delayed snapshot overwrote new membership", fresh, err)
	}
	b, err := msgpack.Marshal(proto.Push{Sequence: -3, OpCode: 601551, Data: fresh})
	if err != nil {
		t.Fatal(err)
	}
	wires["freshAfterMove"] = base64.StdEncoding.EncodeToString(b)
	call("applyAgain", "teamJoin", sessions[2], map[string]any{"teamId": newID}, true)
	call("permitAgain", "teamApplyPermit", sessions[0], map[string]any{"playerId": ids[1]}, true)
	// Interleave a captain selecting the peer with that real peer leaving. The
	// final committed party must never retain an ownership reference to a leaver.
	type concurrentResult struct {
		op  string
		out message.Result
		err error
	}
	results := make(chan concurrentResult, 2)
	for _, job := range []struct {
		op      string
		session *message.Session
		args    any
	}{{"embattle", sessions[0], formationArgs}, {"teamLeave", sessions[2], nil}} {
		job := job
		go func() {
			out, err := reg.Dispatch(job.session, proto.Request{Sequence: 62, Module: "teamPve", Operation: job.op, Data: job.args})
			results <- concurrentResult{job.op, out, err}
		}()
	}
	for range 2 {
		result := <-results
		if result.err != nil || (result.op == "teamLeave" && result.out.Response.Code != nil) {
			t.Fatal("concurrent real member leave failed", result.op, result.out.Response, result.err)
		}
	}
	actual := call("afterConcurrentLeave", "teamMy", sessions[0], nil, true).Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam)
	if len(actual.Teammate) != 1 || actual.Teammate[0].PlayerID != ids[0] {
		t.Fatal("concurrent leave lost actual membership", actual)
	}
	if actual.FightTeam != nil {
		for _, g := range actual.FightTeam.GiantList {
			if g.PlayerID == ids[1] {
				t.Fatal("interleaved embattle retained departed player", g)
			}
		}
	}
	call("leave", "teamLeave", sessions[0], nil, true)
	reopened := open()
	defer reopened.Close()
	ctx.Store = reopened
	call("reopenedEmpty", "teamMy", sessions[0], nil, true)
	if file := os.Getenv("SHIGUANG_TEAM_PVE_LOBBY_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
