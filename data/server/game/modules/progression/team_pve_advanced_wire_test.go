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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

func TestTeamPveAdvancedRoutesDualWindowWire(t *testing.T) {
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
			r.Set(gameplay.Key(2004, 970), 1)
			r.Set(gameplay.Key(2004, 5005), 1)
			r.Set(gameplay.Key(2004, 8005), 1)
			lv := int64(2 - i)
			r.Set(gameplay.Key(1071, 115034), 1)
			r.Set(gameplay.Key(48071, 115034), 9*lv)
			for _, star := range cfg.Tables["HolyPetStar"] {
				if star.N("belong") == 115034 {
					r.Set(gameplay.Key(46071, star.N("tid")), lv)
				}
			}
			r.Set(gameplay.Key(16122, 123091), lv)
			if r.Data == nil {
				r.Data = map[string]json.RawMessage{}
			}
			r.Data[gameplay.PloyKey] = json.RawMessage(fmt.Sprintf("{\"123091\":{\"%d\":1}}", lv))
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
	pets[0] = map[string]any{"playerId": ids[1], "petTid": int64(115034)}
	ploys[0] = map[string]any{"playerId": ids[1], "ployTid": int64(123091), "level": int64(999)}
	formationArgs := map[string]any{"giantList": giants, "petList": pets, "ployList": ploys, "carTid": int64(0)}
	call("nonCaptainEmbattle", "embattle", sessions[2], formationArgs, false)
	call("embattle", "embattle", sessions[0], formationArgs, true)
	selected := call("myFormation", "teamMy", sessions[0], nil, true).Response.Data.(map[string]any)["team"].(*gameplay.TeamPveTeam).FightTeam
	if selected == nil || len(selected.GiantList) != 25 || selected.GiantList[0].Power == 9007199254740991 || selected.GiantList[1].Level != 1 || selected.Power <= 0 {
		t.Fatal("embattle trusted client display statistics", selected)
	}
	call("ready", "teamReady", sessions[2], nil, true)
	call("lock", "teamLock", sessions[0], nil, true)
	call("buffList", "buffList", sessions[0], nil, true)
	call("stepOut", "teamStepOut", sessions[0], nil, true)
	call("earlyTakeover", "teamTakeOver", sessions[2], nil, false)
	now += 301
	call("takeover", "teamTakeOver", sessions[2], nil, true)
	call("comeBack", "teamComeBack", sessions[2], nil, true)
	call("battle", "battle", sessions[2], nil, true)
	call("repeatBattle", "battle", sessions[2], nil, false)
	call("reports", "fightReport", sessions[2], nil, true)
	for i, s := range sessions {
		battlePushes := 0
		for j, p := range ctx.Drain(s) {
			if p.OpCode == 601555 {
				battlePushes++
			}
			b, err := msgpack.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			wires[fmt.Sprintf("drain-%d-%d", i, j)] = base64.StdEncoding.EncodeToString(b)
		}
		if battlePushes != 1 {
			t.Fatalf("window %d battle pushes %d", i, battlePushes)
		}
	}
	// Seed only a pending stage choice in this test's isolated world. The
	// production choice generator and battle effect have separate gameplay
	// coverage; here both stores and all protocol handlers remain real.
	var stage, firstBuff int64
	options := []int64{}
	for _, row := range cfg.Tables["TeamPve"] {
		raw, _ := row["buff"].(string)
		if row.N("difficulty") != 1 || raw == "" {
			continue
		}
		stage = row.N("level")
		for _, entry := range strings.Split(raw, "|") {
			id, err := strconv.ParseInt(strings.Split(entry, "=")[0], 10, 64)
			if err != nil || cfg.Get("TeamPveBuff", id) == nil {
				t.Fatal("configured buff unavailable", err)
			}
			options = append(options, id)
			if len(options) == 2 {
				break
			}
		}
		break
	}
	if len(options) != 2 {
		t.Fatal("configured choice pair missing")
	}
	firstBuff = options[0]
	_, err = store.Transaction(world, func() *storage.Role { return teamPveLobbyInitial(world) }, func(r *storage.Role) error {
		var data map[string]any
		if err := json.Unmarshal(r.Data[gameplay.TeamPveLobbyKey], &data); err != nil {
			return err
		}
		record := data["teams"].(map[string]any)[fmt.Sprint(teamID)].(map[string]any)
		team := record["team"].(map[string]any)
		team["storey"] = stage
		team["buffOptions"] = options
		combat := record["combat"].(map[string]any)
		combat["buffOptions"] = options
		combat["buffSelected"] = 0
		combat["buffDeadline"] = 0
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		r.Data[gameplay.TeamPveLobbyKey] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("buffOffer", "teamMy", sessions[2], nil, true)
	args := map[string]any{"storey": stage}
	call("nonCaptainCountdown", "buffCountdown", sessions[0], args, false)
	countdown := call("countdown", "buffCountdown", sessions[2], args, true)
	repeat := call("countdownRepeat", "buffCountdown", sessions[2], args, true)
	if countdown.Response.Data.(map[string]any)["choiceDeadline"] != repeat.Response.Data.(map[string]any)["choiceDeadline"] {
		t.Fatal("countdown replay extended deadline")
	}
	call("battleBeforeChoice", "battle", sessions[2], nil, false)
	vote := map[string]any{"storey": stage, "buffTid": firstBuff, "settle": false}
	call("nonCaptainVote", "buffVote", sessions[0], vote, false)
	call("invalidVote", "buffVote", sessions[2], map[string]any{"storey": stage, "buffTid": int64(999999), "settle": true}, false)
	call("vote", "buffVote", sessions[2], vote, true)
	call("duplicateVote", "buffVote", sessions[2], vote, false)
	listed := call("selectedBuffList", "buffList", sessions[2], nil, true)
	if listed.Response.Data.(map[string]any)["buffList"].(map[int64]int64)[firstBuff] != 1 {
		t.Fatal("buff not exactly once")
	}
	for i, s := range sessions {
		n := 0
		selectedPushes := 0
		for j, p := range ctx.Drain(s) {
			if p.OpCode != 601556 {
				continue
			}
			n++
			if len(p.Data.(map[string]any)["selected"].([]map[string]any)) > 0 {
				selectedPushes++
			}
			b, err := msgpack.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			wires[fmt.Sprintf("buffDrain-%d-%d", i, j)] = base64.StdEncoding.EncodeToString(b)
		}
		// Once selected, the queued earlier countdown must not reset the UI.
		if n != 1 || selectedPushes != 1 {
			t.Fatalf("window %d countdown/vote pushes %d, selected %d", i, n, selectedPushes)
		}
	}
	reopened := open()
	defer reopened.Close()
	saved, err := reopened.LoadOrCreate(world, nil)
	if err != nil {
		t.Fatal(err)
	}
	var savedData map[string]any
	if err = json.Unmarshal(saved.Data[gameplay.TeamPveLobbyKey], &savedData); err != nil {
		t.Fatal(err)
	}
	savedCombat := savedData["teams"].(map[string]any)[fmt.Sprint(teamID)].(map[string]any)["combat"].(map[string]any)
	if savedCombat["buffs"].(map[string]any)[fmt.Sprint(firstBuff)] != float64(1) {
		t.Fatal("buff lost after store reopen")
	}
	if file := os.Getenv("SHIGUANG_TEAM_PVE_ADVANCED_WIRE"); file != "" {
		b, err := json.MarshalIndent(wires, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
