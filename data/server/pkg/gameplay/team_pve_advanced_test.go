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

func teamPveAdvancedFixture(t *testing.T) (*Engine, *storage.Role, *storage.Role, map[string]*storage.Role) {
	t.Helper()
	e := teamPveTestEngine(t)
	n := time.Now().UnixNano() % 1000000000
	a := teamPveTestRole(t, e, n+301, fmt.Sprint("advanced-a-", n))
	b := teamPveTestRole(t, e, n+302, fmt.Sprint("advanced-b-", n))
	for i, r := range []*storage.Role{a, b} {
		r.Set(Key(2004, 970), 1)
		r.Set(Key(2004, 5005), 1)
		r.Set(Key(2004, 8005), 1)
		lv := int64(2 - i)
		r.Set(Key(1071, 115034), 1)
		r.Set(Key(48071, 115034), 9*lv)
		for _, star := range e.holyStars(115034) {
			r.Set(Key(46071, star.N("tid")), lv)
		}
		p := ployInventory{123091: map[int64]int64{lv: 1}}
		e.ployProject(r, p)
		if err := writePrivate(r, PloyKey, p); err != nil {
			t.Fatal(err)
		}
	}
	shared := &storage.Role{ID: n + 9000000, Account: fmt.Sprint("\x00system/advanced-", n), Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, b.Account: b, shared.Account: shared}
	call := func(r *storage.Role, op string, args gameconfig.Row) any {
		t.Helper()
		v, err := e.TeamPveLobbyCommand(shared, r, roles, op, args)
		if err != nil {
			t.Fatal(op, err)
		}
		return v
	}
	created := call(a, "teamCreate", gameconfig.Row{"teamName": "多人神话"}).(map[string]any)["team"].(*TeamPveTeam)
	call(b, "teamJoin", gameconfig.Row{"teamId": created.TeamID})
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": b.ID})
	call(b, "teamReady", nil)
	f := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
	f.Giants[0] = TeamPveGiant{PlayerID: a.ID, Tid: 102001}
	f.Giants[1] = TeamPveGiant{PlayerID: b.ID, Tid: 102001}
	f.Pets[0] = TeamPvePet{PlayerID: b.ID, PetTid: 115034}
	f.Ploys[0] = TeamPvePloy{PlayerID: b.ID, PloyTid: 123091, Level: 999}
	call(a, "embattle", gameconfig.Row{"formation": f})
	call(a, "teamLock", nil)
	return e, shared, a, roles
}

func TestTeamPveAdvancedActualOwnersFrozenSkillsAndBattle(t *testing.T) {
	e, shared, a, roles := teamPveAdvancedFixture(t)
	l, err := e.teamPveRead(shared)
	if err != nil {
		t.Fatal(err)
	}
	team := l.Teams[l.Membership[a.ID]]
	if team.Team.FightTeam.PloyList[0].Level != 1 {
		t.Fatal("trusted forged myth level or borrowed captain")
	}
	combat := team.Combat.Own.restore()
	holy, myth := 0, 0
	for _, s := range combat.Skills {
		if s.Tid == 13400 {
			holy++
			if s.Level != 1 {
				t.Fatal("holy used captain level")
			}
		}
		if s.Tid == 70001 {
			myth++
			if s.Level != 1 {
				t.Fatal("myth used captain level")
			}
		}
	}
	if holy != 1 || myth != 1 || combat.Bonuses[155] <= 0 || combat.Bonuses[156] <= 0 {
		t.Fatal("actual holy/myth skills or properties missing", holy, myth, combat.Bonuses)
	}
	before, _ := json.Marshal(roles)
	enemy, err := e.teamPveEnemyCombat(e.Config.Get("TeamPve", 10001))
	if err != nil {
		t.Fatal(err)
	}
	result, err := battle.RunTeamPve(e.Config, combat, enemy, 31)
	if err != nil || result.Report == "" {
		t.Fatal("real advanced battle", err)
	}
	after, _ := json.Marshal(roles)
	if string(before) != string(after) {
		t.Fatal("combat projection mutated real owner")
	}
	base := combat
	base.Skills = nil
	base.Bonuses = nil
	plain, err := battle.RunTeamPve(e.Config, base, enemy, 31)
	if err != nil {
		t.Fatal(err)
	}
	var enrichedReport, plainReport battle.Report
	if err = json.Unmarshal([]byte(result.Report), &enrichedReport); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(plain.Report), &plainReport); err != nil {
		t.Fatal(err)
	}
	enrichedEvents, _ := json.Marshal(enrichedReport.Items)
	plainEvents, _ := json.Marshal(plainReport.Items)
	if string(enrichedEvents) == string(plainEvents) {
		t.Fatal("advanced skills had no actual effect")
	}
	// Upgraded myth skill IDs are not all in Ploy.fight_skill. They must
	// still obey the same actual 155/156 strategy recognition rule.
	probe := battle.Team{HP: 1000000, Attack: 1, Giants: []battle.Giant{{Tid: 102001, Slot: 1, Skill: 1, Level: 1}}, Skills: []battle.ExtraSkill{{Tid: 70002, Level: 1, Passive: true}}}
	defender := probe
	defender.Skills = nil
	defender.Bonuses = map[int64]int64{155: 1000}
	ignored, err := battle.RunTeamPve(e.Config, probe, defender, 8)
	if err != nil {
		t.Fatal(err)
	}
	var ignoredReport battle.Report
	if err = json.Unmarshal([]byte(ignored.Report), &ignoredReport); err != nil {
		t.Fatal(err)
	}
	seenIgnore := false
	for _, item := range ignoredReport.Items {
		if len(item) == 5 && gameconfig.Number(item[0]) == 1 && gameconfig.Number(item[3]) == 50002 {
			seenIgnore = true
		}
	}
	if !seenIgnore {
		t.Fatal("upgraded myth strategy escaped recognition")
	}
	// Lost selected ownership must be rejected when preparing the next lock.
	owner := roles[team.Accounts[team.Team.FightTeam.PetList[0].PlayerID]]
	owner.Set(Key(1071, 115034), 0)
	if _, err = e.teamPveOwnCombat(team, roles); !IsRefusal(err) {
		t.Fatal("missing holy owner accepted", err)
	}
	if len(team.Combat.Own.restore().Skills) != len(combat.Skills) {
		t.Fatal("frozen formation mutated")
	}
}

func TestTeamPveAdvancedMySQLConcurrentBattleRollbackReopen(t *testing.T) {
	e, shared, a, roles := teamPveAdvancedFixture(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if cfg := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); cfg != "" {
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
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		second = open()
		defer second.Close()
	}
	inits := map[string]func() *storage.Role{}
	for _, r := range roles {
		inits[r.Account] = func() *storage.Role { return egyptAutoClone(r) }
	}
	run := func(s *storage.Store, abort bool) error {
		_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			_, err := e.TeamPveLobbyCommand(rs[shared.Account], rs[a.Account], rs, "battle", nil)
			if err != nil {
				return err
			}
			if abort {
				return errors.New("advanced battle rollback")
			}
			return nil
		})
		return err
	}
	if err := run(first, true); err == nil || IsRefusal(err) {
		t.Fatal("rollback not reached", err)
	}
	ch := make(chan error, 12)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		s := first
		if i%2 == 1 {
			s = second
		}
		wg.Add(1)
		go func() { defer wg.Done(); ch <- run(s, false) }()
	}
	wg.Wait()
	close(ch)
	n := 0
	for err := range ch {
		if err == nil {
			n++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("duplicate advanced battle", n)
	}
	reopen := open()
	defer reopen.Close()
	world, err := reopen.LoadOrCreate(shared.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	l, err := e.teamPveRead(world)
	if err != nil {
		t.Fatal(err)
	}
	if l.Teams[l.Membership[a.ID]].Combat.Attempt != 1 {
		t.Fatal("advanced commit not durable")
	}
	r, err := reopen.LoadOrCreate(a.Account, nil)
	if err != nil {
		t.Fatal(err)
	}
	reports, err := readPrivate[[]teamPveReport](r, "teamPve:reports")
	if err != nil || len(reports) != 1 {
		t.Fatal("advanced replay not durable", err)
	}
	if _, err = e.FightReplay(r, reports[0].ReportID); err != nil {
		t.Fatal(err)
	}
}
