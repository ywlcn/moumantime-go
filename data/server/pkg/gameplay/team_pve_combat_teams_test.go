package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTeamPveActualConfiguredEnemyAndOwnedFormation(t *testing.T) {
	e := teamPveTestEngine(t)
	row := e.Config.Get("TeamPve", 10001)
	enemy, err := e.teamPveEnemyCombat(row)
	if err != nil {
		t.Fatal(err)
	}
	if len(enemy.Giants) != 25 || len(enemy.Pets) != 3 || enemy.HP != row.N("hp") || enemy.Attack != row.N("attack") || enemy.Bonuses[134] != 4 || enemy.Bonuses[137] != 3 {
		t.Fatal("actual enemy attributes missing")
	}
	a := teamPveTestRole(t, e, 41, "team-pve-owner-a")
	b := teamPveTestRole(t, e, 42, "team-pve-owner-b")
	a.Set(Key(10022, 102001), 1000000)
	b.Set(Key(10022, 102001), 3000000)
	f := &TeamPveFightTeam{GiantList: []TeamPveGiant{{PlayerID: a.ID, Tid: 102001}, {PlayerID: b.ID, Tid: 102001}}}
	team := &teamPveRecord{Team: TeamPveTeam{Captain: a.ID, Difficulty: 1, FightTeam: f}, Accounts: map[int64]string{a.ID: a.Account, b.ID: b.Account}}
	own, err := e.teamPveOwnCombat(team, map[string]*storage.Role{a.Account: a, b.Account: b})
	if err != nil {
		t.Fatal(err)
	}
	if len(own.Giants) != 2 || own.Giants[0].Attack == own.Giants[1].Attack {
		t.Fatal("owners stats not distinct")
	}
	result, err := battle.RunTeamPve(e.Config, own, enemy, 42)
	if err != nil {
		t.Fatal(err)
	}
	if result.Report == "" || result.Round < 1 {
		t.Fatal("actual combat report missing")
	}
	f.GiantList[1].PlayerID = 99
	if _, err = e.teamPveOwnCombat(team, map[string]*storage.Role{a.Account: a, b.Account: b}); !IsRefusal(err) {
		t.Fatal("forged owner accepted", err)
	}
}

func TestTeamPveChallengeLockFightReplayAndTakeover(t *testing.T) {
	e := teamPveTestEngine(t)
	now := e.Now()
	e.Now = func() time.Time { return now }
	a := teamPveTestRole(t, e, 81, "combat-owner-a")
	b := teamPveTestRole(t, e, 82, "combat-owner-b")
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/combat-test", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, b.Account: b, shared.Account: shared}
	call := func(r *storage.Role, op string, args gameconfig.Row) any {
		t.Helper()
		out, err := e.TeamPveLobbyCommand(shared, r, roles, op, args)
		if err != nil {
			t.Fatal(op, err)
		}
		return out
	}
	created := call(a, "teamCreate", gameconfig.Row{"teamName": "实战队伍"}).(map[string]any)["team"].(*TeamPveTeam)
	call(b, "teamJoin", gameconfig.Row{"teamId": created.TeamID})
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": b.ID})
	call(b, "teamReady", nil)
	input := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
	input.Giants[0] = TeamPveGiant{PlayerID: a.ID, Tid: 102001}
	input.Giants[1] = TeamPveGiant{PlayerID: b.ID, Tid: 102001}
	call(a, "embattle", gameconfig.Row{"formation": input})
	call(a, "teamLock", nil)
	if Get(a, 4301) != 1 || Get(b, 4301) != 1 {
		t.Fatal("attempts not committed")
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamLock", nil); !IsRefusal(err) {
		t.Fatal("lock replay consumed attempt")
	}
	call(a, "teamStepOut", nil)
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "teamTakeOver", nil); !IsRefusal(err) {
		t.Fatal("early takeover")
	}
	now = now.Add(5 * time.Minute)
	call(b, "teamTakeOver", nil)
	call(b, "teamComeBack", nil)
	out := call(b, "battle", nil).(map[string]any)
	result := out["result"].(battle.Result)
	if result.Report == "" {
		t.Fatal("empty fight")
	}
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "battle", nil); !IsRefusal(err) {
		t.Fatal("same-tick repeat battle")
	}
	for _, r := range []*storage.Role{a, b} {
		records := call(r, "fightReport", nil).(map[string]any)["reportList"].([]teamPveReport)
		if len(records) != 1 || records[0].ReportID == "" {
			t.Fatal("report missing")
		}
		saved, err := e.FightReplay(r, records[0].ReportID)
		if err != nil || saved.(map[string]any)["fightResult"].(battle.Result).Report != result.Report {
			t.Fatal("replay mismatch", err)
		}
	}
	ar := call(a, "fightReport", nil).(map[string]any)["reportList"].([]teamPveReport)
	if _, err := e.FightReplay(b, ar[0].ReportID); !IsRefusal(err) {
		t.Fatal("cross-player private replay exposed", err)
	}
}

func TestTeamPveCombatMySQLConcurrentRollbackReopen(t *testing.T) {
	e := teamPveTestEngine(t)
	nonce := time.Now().UnixNano() % 1000000000000
	a := teamPveTestRole(t, e, nonce+71, fmt.Sprint("pve-combat-a-", nonce))
	shared := &storage.Role{ID: nonce + 9000000, Account: fmt.Sprint("\x00system/pve-combat-", nonce), Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, shared.Account: shared}
	for _, op := range []string{"teamCreate", "embattle", "teamLock"} {
		args := gameconfig.Row{"teamName": "真实实战"}
		if op == "embattle" {
			input := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
			input.Giants[0] = TeamPveGiant{PlayerID: a.ID, Tid: 102001}
			args = gameconfig.Row{"formation": input}
		}
		if _, err := e.TeamPveLobbyCommand(shared, a, roles, op, args); err != nil {
			t.Fatal(op, err)
		}
	}
	cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if cfg != "" {
			s, err = storage.OpenConfig(cfg)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := open()
	defer first.Close()
	second := first
	if cfg != "" {
		second = open()
		defer second.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range roles {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	call := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.TeamPveLobbyCommand(rs[shared.Account], rs[a.Account], rs, "battle", nil)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("injected rollback")
			}
			return nil
		})
		return err
	}
	if err := call(first, true); err == nil || IsRefusal(err) {
		t.Fatal("did not reach rollback", err)
	}
	ch := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		s := first
		if i%2 == 1 {
			s = second
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- call(s, false) }()
	}
	wg.Wait()
	close(ch)
	count := 0
	for err := range ch {
		if err == nil {
			count++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatal("repeat battle", count)
	}
	reopened := open()
	defer reopened.Close()
	actor, err := reopened.LoadOrCreate(a.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	world, err := reopened.LoadOrCreate(shared.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	l, err := e.teamPveRead(world)
	if err != nil {
		t.Fatal(err)
	}
	team := l.Teams[l.Membership[a.ID]]
	if team == nil || team.Combat.Attempt != 1 || Get(actor, 4301) != 1 {
		t.Fatal("combat transaction not durable")
	}
	records, err := readPrivate[[]teamPveReport](actor, "teamPve:reports")
	if err != nil || len(records) != 1 {
		t.Fatal("report not durable", err)
	}
	if _, err = e.FightReplay(actor, records[0].ReportID); err != nil {
		t.Fatal(err)
	}
	// Use the same two independent stores for a real offered-buff transaction.
	var buffID, storey int64
	_, err = first.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		l, err := e.teamPveRead(rs[shared.Account])
		if err != nil {
			return err
		}
		team := l.Teams[l.Membership[a.ID]]
		for _, row := range e.Config.Tables["TeamPve"] {
			if row.N("difficulty") == 1 && row["buff"] != "" {
				team.Team.Storey = row.N("level")
				if err = e.teamPveChooseBuff(team, row); err != nil {
					return err
				}
				if len(team.Combat.BuffOptions) == 2 {
					storey = team.Team.Storey
					buffID = team.Combat.BuffOptions[0]
					break
				}
			}
		}
		if buffID == 0 {
			return errors.New("no actual buff offers")
		}
		return writePrivate(rs[shared.Account], TeamPveLobbyKey, l)
	})
	if err != nil {
		t.Fatal(err)
	}
	vote := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.TeamPveLobbyCommand(rs[shared.Account], rs[a.Account], rs, "buffVote", gameconfig.Row{"storey": storey, "buffTid": buffID})
			if err != nil {
				return err
			}
			if abort {
				return errors.New("buff rollback")
			}
			return nil
		})
		return err
	}
	if err = vote(first, true); err == nil || IsRefusal(err) {
		t.Fatal("buff rollback did not run", err)
	}
	ch = make(chan error, 12)
	for i := 0; i < 12; i++ {
		s := first
		if i%2 == 1 {
			s = second
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- vote(s, false) }()
	}
	wg.Wait()
	close(ch)
	count = 0
	for err := range ch {
		if err == nil {
			count++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatal("duplicate buff committed", count)
	}
	last := open()
	defer last.Close()
	world, err = last.LoadOrCreate(shared.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	l, err = e.teamPveRead(world)
	if err != nil {
		t.Fatal(err)
	}
	if l.Teams[l.Membership[a.ID]].Combat.Buffs[buffID] != 1 {
		t.Fatal("buff not durably exactly once")
	}
}

func TestTeamPveBuffOffersCommitAndActualSkill(t *testing.T) {
	e := teamPveTestEngine(t)
	a := teamPveTestRole(t, e, 98, "pve-buff-owner")
	team := &teamPveRecord{Team: TeamPveTeam{Captain: a.ID, Storey: 10}, Combat: &teamPveCombatState{Buffs: map[int64]int64{}}}
	var row gameconfig.Row
	for _, r := range e.Config.Tables["TeamPve"] {
		raw, _ := r["buff"].(string)
		if r.N("difficulty") == 1 && raw != "" {
			row = r
			break
		}
	}
	if row == nil {
		t.Fatal("actual buff row missing")
	}
	team.Team.Storey = row.N("level")
	if err := e.teamPveChooseBuff(team, row); err != nil {
		t.Fatal(err)
	}
	if len(team.Combat.BuffOptions) != 2 || team.Combat.BuffOptions[0] == team.Combat.BuffOptions[1] {
		t.Fatal("two distinct actual offers missing")
	}
	id := team.Combat.BuffOptions[0]
	out, err := e.teamPveBuffCommand(team, a, "buffCountdown", gameconfig.Row{"storey": team.Team.Storey})
	if err != nil || out.(map[string]any)["choiceDeadline"].(int64) <= e.Sec()*1000 {
		t.Fatal("countdown", err)
	}
	if _, err = e.teamPveBuffCommand(team, a, "buffVote", gameconfig.Row{"storey": team.Team.Storey, "buffTid": int64(999999)}); !IsRefusal(err) {
		t.Fatal("foreign buff accepted")
	}
	if _, err = e.teamPveBuffCommand(team, a, "buffVote", gameconfig.Row{"storey": team.Team.Storey, "buffTid": id}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.teamPveBuffCommand(team, a, "buffVote", gameconfig.Row{"storey": team.Team.Storey, "buffTid": id}); !IsRefusal(err) {
		t.Fatal("duplicate buff granted")
	}
	if team.Combat.Buffs[id] != 1 || len(team.Team.BuffOptions) != 0 {
		t.Fatal("buff not saved")
	}
	// The real configured effect is exercised by the same passive skill path used by combat.
	own := battle.Team{HP: 100000, Attack: 10000, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	enemy := own
	base, err := battle.RunTeamPve(e.Config, own, enemy, 10)
	if err != nil {
		t.Fatal(err)
	}
	own.Skills = []battle.ExtraSkill{{Tid: e.Config.Get("TeamPveBuff", 1).N("skill"), Level: 1, Passive: true}}
	buffed, err := battle.RunTeamPve(e.Config, own, enemy, 10)
	if err != nil {
		t.Fatal(err)
	}
	damage := func(result battle.Result) int64 {
		var report battle.Report
		if err := json.Unmarshal([]byte(result.Report), &report); err != nil {
			t.Fatal(err)
		}
		for _, item := range report.Items {
			if len(item) > 3 && gameconfig.Number(item[0]) == 3 && gameconfig.Number(item[2]) == 1 {
				return gameconfig.Number(item[3])
			}
		}
		return 0
	}
	if damage(buffed) <= damage(base) {
		t.Fatal("configured buff has no combat effect")
	}
	if err = e.teamPveChooseBuff(team, gameconfig.Row{"buff": ""}); err != nil || len(team.Combat.BuffOptions) != 0 {
		t.Fatal("old choice replayed")
	}
}

func TestTeamPveMixedBossAllConfiguredStages(t *testing.T) {
	e := teamPveTestEngine(t)
	a := teamPveTestRole(t, e, 133, "mixed-owner")
	g, err := e.combatGiant(a, 102001, 1)
	if err != nil {
		t.Fatal(err)
	}
	own := battle.Team{Giants: []battle.Giant{g}, HP: 100000000000000, Attack: 1000000}
	count := 0
	for _, row := range e.Config.Tables["TeamPve"] {
		boss := e.Config.Get("TeamPveBoss", row.N("boss")).N("boss")
		if boss == 0 {
			continue
		}
		count++
		enemy, err := e.teamPveEnemyCombat(row)
		if err != nil {
			t.Fatalf("stage %d: %v", row.N("tid"), err)
		}
		if enemy.BossTid != boss || len(enemy.Giants) != len(row.A("giant_effect_list")) || enemy.HP <= row.N("hp") || enemy.Attack <= row.N("attack") {
			t.Fatal("mixed army or boss lost", row.N("tid"))
		}
		result, err := battle.RunTeamPve(e.Config, own, enemy, 73)
		if err != nil {
			t.Fatalf("stage %d run: %v", row.N("tid"), err)
		}
		if result.Report == "" || result.Round < 1 || (result.Win && result.Damage < enemy.HP) {
			t.Fatal("no actual mixed battle", row.N("tid"), result.Round, result.Damage)
		}
		if _, err = battle.Run(e.Config, own, enemy, 73); err == nil {
			t.Fatal("mixed mode escaped TeamPve")
		}
	}
	if count != 9 {
		t.Fatal("mixed stage coverage changed", count)
	}
	// Isolate turn selection from configured lethal/control effects: the
	// two real modes must emit boss slot 0 followed by army slot 1.
	enemy, err := e.teamPveEnemyCombat(e.Config.Get("TeamPve", 10020))
	if err != nil {
		t.Fatal(err)
	}
	boss := e.Config.Get("FightBoss", enemy.BossTid)
	boss["skill_list"] = []any{int64(1)}
	boss["skill_lv_list"] = []any{int64(1)}
	e.Config.Get("FightSkill", 1)["probability"] = int64(1000)
	enemy.HP, enemy.Attack, enemy.Skills, enemy.Bonuses = 100000000, 1, nil, nil
	enemy.Giants = []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}
	own = battle.Team{HP: 100000000, Attack: 1, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}}
	result, err := battle.RunTeamPve(e.Config, own, enemy, 73)
	if err != nil {
		t.Fatal(err)
	}
	var report battle.Report
	if err = json.Unmarshal([]byte(result.Report), &report); err != nil {
		t.Fatal(err)
	}
	slots := []int64{}
	for _, item := range report.Items {
		if len(item) == 5 && gameconfig.Number(item[0]) == 1 && gameconfig.Number(item[1]) == 1 {
			slots = append(slots, gameconfig.Number(item[4]))
		}
	}
	if len(slots) < 2 || slots[0] != 0 || slots[1] != 1 {
		t.Fatal("boss/army turn selection missing", slots)
	}
}

func TestTeamPveFinishedChallengePrepareAndLeave(t *testing.T) {
	e := teamPveTestEngine(t)
	a := teamPveTestRole(t, e, 141, "finished-owner")
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/finished-test", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, shared.Account: shared}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamCreate", gameconfig.Row{"teamName": "结束重开"}); err != nil {
		t.Fatal(err)
	}
	l, err := e.teamPveRead(shared)
	if err != nil {
		t.Fatal(err)
	}
	team := l.Teams[l.Membership[a.ID]]
	team.Team.TeamState = 1
	team.Team.Teammate[0].State = 5
	team.Combat = &teamPveCombatState{Finished: true}
	if err := writePrivate(shared, TeamPveLobbyKey, l); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamReady", nil); err != nil {
		t.Fatal("finished prepare", err)
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamLeave", nil); err != nil {
		t.Fatal("finished leave", err)
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamCreate", gameconfig.Row{"teamName": "再次建队"}); err != nil {
		t.Fatal("finished recreate", err)
	}
}
