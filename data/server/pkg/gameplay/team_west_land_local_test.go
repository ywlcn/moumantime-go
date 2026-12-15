package gameplay

import (
	"encoding/json"
	"fmt"
	"reflect"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTeamWestLandLocalProductionExploreCombatAndReopen(t *testing.T) {
	e := teamPveTestEngine(t)
	now, _, _ := e.activityPeriod()
	now += 3600
	e.Now = func() time.Time { return time.Unix(now, 0) }
	dir := t.TempDir()
	s, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	init := map[string]func() *storage.Role{"world": func() *storage.Role { return &storage.Role{ID: 999, Account: "world", Attributes: map[string]any{}} }}
	for _, id := range []int64{1, 2} {
		id := id
		account := fmt.Sprint(id)
		init[account] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: account, Attributes: map[string]any{}}
			r.Set(Key(2004, 8030), 1)
			r.Set(1061, 1)
			r.Set(7001, "成员"+account)
			r.Set(Key(13005, 101000), 100)
			r.Set(Key(13005, 101055), 37)
			r.Set(Key(13005, 101052), 23)
			return r
		}
	}
	noticeScope, err := e.ChatScope(init["1"](), "1005-867")
	if err != nil {
		t.Fatal(err)
	}
	init[noticeScope] = func() *storage.Role { return ChatInitial(noticeScope) }
	call := func(account, op string, args gameconfig.Row) (any, error) {
		if args == nil {
			args = gameconfig.Row{}
		}
		args["activityId"] = int64(867)
		var out any
		_, err := s.TransactionMany(init, func(rows map[string]*storage.Role) error {
			w, a := rows["world"], rows[account]
			if er := e.EnsureTeamWestLandLocalRules(w); er != nil {
				return er
			}
			rules, er := TeamWestLandBoundTeamRules(w)
			if er != nil {
				return er
			}
			switch op {
			case "recoverItem":
				er = e.TeamWestLandRecoverItem(w, a)
			case "buyFund":
				out, er = e.GenericActivityCommand(a, 867, "buyMall", map[string]any{"mallId": int64(2), "count": int64(1)})
			case "teamFundActivateRewardClaim":
				out, er = e.TeamWestLandFundClaim(w, a, rows, rules)
			case "enter", "teamCreate", "teamApply", "teamApplyVerify":
				out, er = e.TeamWestLandTeamCommand(w, a, rules, op, args)
			case "markMonster":
				out, er = e.TeamWestLandMarkMonster(w, a, rules.TeamWestLandMarkRules, args)
			default:
				out, er = e.TeamWestLandExploreCommand(w, a, rules, op, args, rows[noticeScope])
			}
			return er
		})
		return out, err
	}
	must := func(account, op string, args gameconfig.Row) any {
		t.Helper()
		v, er := call(account, op, args)
		if er != nil {
			t.Fatal(op, er)
		}
		return v
	}
	must("1", "enter", nil)
	created := must("1", "teamCreate", gameconfig.Row{"teamName": "西行"}).(map[string]any)
	_ = created
	world, _ := s.LoadOrCreate("world", nil)
	p, _ := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	teamID := p.Users[1].Team
	must("2", "enter", nil)
	must("2", "teamApply", gameconfig.Row{"teamNo": teamID})
	must("1", "teamApplyVerify", gameconfig.Row{"teamNo": teamID, "userIds": []int64{2}, "approved": true})
	first := must("1", "exploreEnter", nil)
	must("2", "exploreEnter", nil)
	world, _ = s.LoadOrCreate("world", nil)
	p, _ = readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	c := p.Teams[teamID].Chapters[1]
	if len(c.Points) != len(e.Config.Get("TeamWestLandMap", c.Map).A("cfg")) {
		t.Fatal("map not generated from config")
	}
	generated := c.Events
	seed := c.Seed
	// Generate independently using only the same period/team/chapter inputs.
	clone := &TeamWestLandExploreTeam{Number: teamID}
	same, er := e.westLandGenerate(&p, clone, 1)
	if er != nil || !reflect.DeepEqual(generated, same.Events) || same.Seed != seed {
		t.Fatal("seed not reproducible", er)
	}
	// Invalid paths are rejected without consuming energy or changing the map.
	if _, er := call("1", "explorePoint", gameconfig.Row{"chapterId": int64(1), "pointId": int64(99999)}); !IsRefusal(er) {
		t.Fatal(er)
	}
	assisted := false
	for step := 0; step < 100; step++ {
		now += 1440 * 6 // Advance the configured clock; never inject energy balances.
		world, _ = s.LoadOrCreate("world", nil)
		p, _ = readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
		team := p.Teams[teamID]
		c = team.Chapters[1]
		if westLandDone(c) {
			break
		}
		view := e.westLandChapterView(c)
		front := view["frontierPointIds"].([]int64)
		if len(front) == 0 {
			t.Fatal("generated map disconnected")
		}
		id := front[0]
		args := gameconfig.Row{"chapterId": int64(1), "pointId": id}
		out := must("1", "explorePoint", args).(map[string]any)
		point := out["view"].(map[string]any)["exploreResult"].(gameconfig.Row)
		if westLandMonster(point) != nil {
			if point.N("eventId") == 1211 {
				must("1", "markMonster", args)
				must("1", "attackMonster", args)
				must("2", "assistAttack", args)
				must("1", "assistReward", args)
				must("2", "assistReward", args)
				if _, er := call("2", "assistReward", args); !IsRefusal(er) {
					t.Fatal("duplicate assistance award", er)
				}
				assisted = true
			} else {
				must("1", "attackMonster", args)
			}
		}
	}
	if !assisted {
		t.Fatal("no generated monsters")
	}
	world, _ = s.LoadOrCreate("world", nil)
	p, _ = readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if !westLandDone(p.Teams[teamID].Chapters[1]) {
		t.Fatal("first chapter did not finish")
	}
	beforeRecover := p.Teams[teamID].Explorers[1].Energy
	now += 1440
	must("1", "recoverItem", nil)
	recovered, _ := s.LoadOrCreate("1", nil)
	wantEnergy := min(int64(20), beforeRecover+1)
	if Get(recovered, Key(13005, 178002)) != wantEnergy || Get(recovered, Key(5005, 178002)) != 20 || Get(recovered, Key(14005, 178002)) != 1440 {
		t.Fatal("configured recovery projection")
	}
	anchor := Get(recovered, Key(4005, 178002))
	must("1", "exploreEnter", nil)
	must("1", "recoverItem", nil)
	recovered, _ = s.LoadOrCreate("1", nil)
	if Get(recovered, Key(13005, 178002)) != wantEnergy || Get(recovered, Key(4005, 178002)) != anchor {
		t.Fatal("exploration and item recovery double credited")
	}
	// Existing daily points and unrelated item stock must survive exploration.
	for _, account := range []string{"1", "2"} {
		r, _ := s.LoadOrCreate(account, nil)
		if Get(r, Key(13005, 101055)) != 37 || Get(r, Key(13005, 101052)) != 23 {
			t.Fatal("exploration overwrote unrelated counters")
		}
	}
	if _, er := call("1", "teamFundActivateRewardClaim", nil); !IsRefusal(er) {
		t.Fatal("unpaid fund accepted", er)
	}
	must("1", "buyFund", nil)
	if _, er := call("1", "teamFundActivateRewardClaim", nil); !IsRefusal(er) {
		t.Fatal("one member fund accepted", er)
	}
	must("2", "buyFund", nil)
	must("1", "teamFundActivateRewardClaim", nil)
	must("2", "teamFundActivateRewardClaim", nil)
	if _, er := call("1", "teamFundActivateRewardClaim", nil); !IsRefusal(er) {
		t.Fatal("duplicate fund award", er)
	}
	for _, account := range []string{"1", "2"} {
		r, _ := s.LoadOrCreate(account, nil)
		if Get(r, Key(13005, 101000)) != 80 {
			t.Fatal("fund did not consume real currency")
		}
	}
	must("1", "goNextChapter", gameconfig.Row{"chapterId": int64(1)})
	must("2", "catchUpChapter", nil)
	before, _ := s.LoadOrCreate("1", nil)
	balance := Get(before, Key(13005, 100001))
	westScore := Get(before, Key(13005, 178004))
	if westScore <= 0 {
		t.Fatal("missing dedicated westland score")
	}
	_, err = s.Transaction("1", nil, func(r *storage.Role) error {
		// Exercise the same daily reset called by normal login Sync.
		e.ResetDaily(r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	logs, _ := readPrivate[TeamWestLandLogs](before, TeamWestLandLogsKey)
	if len(logs.Logs) < 2 || balance <= 5 {
		t.Fatal("real rewards/log production missing")
	}
	s.Close()
	s, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	relogged, err := s.LoadOrCreate("1", nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := relogged.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	projected := map[int64]int64{}
	for i := 0; i < len(snapshot); i += 2 {
		projected[gameconfig.Number(snapshot[i])] = gameconfig.Number(snapshot[i+1])
	}
	if projected[Key(13005, 101055)] != 0 || projected[Key(13005, 178004)] != westScore || projected[Key(13005, 101052)] != 23 {
		t.Fatal("daily reset/relogin snapshot mixed score ownership")
	}
	after := must("1", "exploreEnter", nil).(map[string]any)
	chapter := after["view"].(map[string]any)["currentChapter"].(map[string]any)
	if chapter["chapterId"] != int64(2) {
		t.Fatal("chapter not durable")
	}
	role, _ := s.LoadOrCreate("1", nil)
	if Get(role, Key(13005, 100001)) != balance {
		t.Fatal("reopen minted reward")
	}
	room, err := s.LoadOrCreate(noticeScope, nil)
	if err != nil {
		t.Fatal(err)
	}
	announcements, _, err := ChatRead(room, 0)
	if err != nil {
		t.Fatal(err)
	}
	chests, chapters := 0, 0
	for _, notice := range announcements {
		var v gameconfig.Row
		if err = json.Unmarshal([]byte(notice.Content), &v); err != nil || notice.ContentType != 26 || notice.RoomID != "1005-867" || v.N("playerId") != 1 {
			t.Fatal("invalid native west land notice", notice, err)
		}
		switch v.N("type") {
		case 2:
			chapters++
			if v.N("chapterId") != 1 {
				t.Fatal("incorrect completion", v)
			}
		case 3:
			chests++
			if v.N("eventId") != 2111 || v["awardData"] == nil {
				t.Fatal("incorrect chest award", v)
			}
		default:
			t.Fatal("unexpected marquee type", v)
		}
	}
	wantChests := 0
	for point, event := range generated {
		if point != 1 && event == 2111 {
			wantChests++
		}
	}
	if chests != wantChests || chapters != 1 {
		t.Fatal("missing/duplicate durable notices", chests, wantChests, chapters)
	}
	raw, _ := json.Marshal(map[string]any{"enter": first, "reopen": after})
	if len(raw) == 0 {
		t.Fatal("wire empty")
	}
}

func TestTeamWestLandLocalConcurrentPoint(t *testing.T) {
	e := teamPveTestEngine(t)
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := map[string]func() *storage.Role{"w": func() *storage.Role { return &storage.Role{ID: 999, Account: "w", Attributes: map[string]any{}} }, "a": func() *storage.Role {
		r := &storage.Role{ID: 1, Account: "a", Attributes: map[string]any{}}
		r.Set(Key(2004, 8030), 1)
		return r
	}}
	var point int64
	_, err = s.TransactionMany(init, func(rs map[string]*storage.Role) error {
		w, a := rs["w"], rs["a"]
		if er := e.EnsureTeamWestLandLocalRules(w); er != nil {
			return er
		}
		rules, _ := TeamWestLandBoundTeamRules(w)
		if _, er := e.TeamWestLandTeamCommand(w, a, rules, "teamCreate", gameconfig.Row{"activityId": int64(867), "teamName": "并发"}); er != nil {
			return er
		}
		out, er := e.TeamWestLandExploreCommand(w, a, rules, "exploreEnter", gameconfig.Row{"activityId": int64(867)})
		if er != nil {
			return er
		}
		point = out.(map[string]any)["view"].(map[string]any)["currentChapter"].(map[string]any)["frontierPointIds"].([]int64)[0]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, er := s.TransactionMany(init, func(rs map[string]*storage.Role) error {
				rules, _ := TeamWestLandBoundTeamRules(rs["w"])
				_, er := e.TeamWestLandExploreCommand(rs["w"], rs["a"], rules, "explorePoint", gameconfig.Row{"activityId": int64(867), "chapterId": int64(1), "pointId": point})
				return er
			})
			results <- er
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for er := range results {
		if er == nil {
			success++
		} else if !IsRefusal(er) {
			t.Fatal(er)
		}
	}
	if success != 1 {
		t.Fatal("duplicate point mutation", success)
	}
}
