package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTeamPveEmbattleRealOwnershipStatisticsAndDepartures(t *testing.T) {
	e := teamPveTestEngine(t)
	a, b := teamPveTestRole(t, e, 31, "team-formation-a"), teamPveTestRole(t, e, 32, "team-formation-b")
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/team-formation", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, b.Account: b, shared.Account: shared}
	call := func(r *storage.Role, op string, args gameconfig.Row) any {
		t.Helper()
		out, err := e.TeamPveLobbyCommand(shared, r, roles, op, args)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return out
	}
	teamID := call(a, "teamCreate", gameconfig.Row{"teamName": "真实编队"}).(map[string]any)["team"].(*TeamPveTeam).TeamID
	call(b, "teamJoin", gameconfig.Row{"teamId": teamID})
	call(a, "teamApplyPermit", gameconfig.Row{"playerId": b.ID})
	var pet, ploy int64
	for _, row := range e.Config.Tables["Pet"] {
		if !row.B("holy") {
			pet = row.N("tid")
			break
		}
	}
	for _, row := range e.Config.Tables["Ploy"] {
		if e.ployNormal(row.N("tid")) && row.N("childType") == 1 {
			ploy = row.N("tid")
			break
		}
	}
	if pet == 0 || ploy == 0 {
		t.Fatal("original normal pet/strategy configuration missing")
	}
	b.Set(Key(1071, pet), 1)
	b.Set(Key(2071, pet), 1)
	if err := e.GrantPloy(b, NewAward(), ploy, 1); err != nil {
		t.Fatal(err)
	}
	car := e.Config.Tables["Car"][0].N("tid")
	a.Set(Key(1098, car), 1)
	a.Set(2098, car)
	if err := e.Sync(b); err != nil {
		t.Fatal(err)
	}
	input := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3), CarID: car}
	input.Giants[0] = TeamPveGiant{PlayerID: a.ID, Tid: 102001, Power: 9007199254740991, HP: 9007199254740991}
	input.Giants[1] = TeamPveGiant{PlayerID: b.ID, Tid: 102001, Level: 999999}
	input.Pets[0] = TeamPvePet{PlayerID: b.ID, PetTid: pet, Level: 999999}
	input.Ploys[0] = TeamPvePloy{PlayerID: b.ID, PloyTid: ploy, Level: 999999}
	if _, err := e.TeamPveLobbyCommand(shared, b, roles, "embattle", gameconfig.Row{"formation": input}); !IsRefusal(err) {
		t.Fatal("noncaptain formation accepted", err)
	}
	call(a, "embattle", gameconfig.Row{"formation": input})
	view, err := e.TeamPveLobbyView(shared, a)
	if err != nil {
		t.Fatal(err)
	}
	f := view.FightTeam
	if f == nil || f.Power <= 0 || f.GiantList[0].Power == input.Giants[0].Power || f.GiantList[1].Level != 1 || f.PetList[0].Level != 1 || f.PloyList[0].Level != 1 || f.CarTid != car {
		t.Fatalf("client statistics trusted or actual gear omitted: %+v", f)
	}
	before, _ := json.Marshal(shared)
	invalid := input
	invalid.Giants = append([]TeamPveGiant(nil), input.Giants...)
	invalid.Giants[2] = invalid.Giants[0]
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": invalid}); !IsRefusal(err) {
		t.Fatal("duplicate owned giant accepted", err)
	}
	invalid.Giants[2] = TeamPveGiant{PlayerID: 999, Tid: 102001}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": invalid}); !IsRefusal(err) {
		t.Fatal("nonmember giant accepted", err)
	}
	invalid.Giants[2] = TeamPveGiant{PlayerID: a.ID, Tid: 999999}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": invalid}); !IsRefusal(err) {
		t.Fatal("unowned giant accepted", err)
	}
	after, _ := json.Marshal(shared)
	if string(before) != string(after) {
		t.Fatal("refused formation changed committed world")
	}
	// Later growth refreshes selected statistics from the owner, not the saved DTO.
	b.Set(Key(2022, 102001), 2)
	if err := e.Sync(b); err != nil {
		t.Fatal(err)
	}
	call(a, "teamMy", nil)
	view, _ = e.TeamPveLobbyView(shared, a)
	if view.FightTeam.GiantList[1].Level != 2 {
		t.Fatal("selected member statistics remained stale")
	}
	call(a, "teamTransfer", gameconfig.Row{"playerId": b.ID})
	view, _ = e.TeamPveLobbyView(shared, a)
	if view.FightTeam.CarTid != 0 {
		t.Fatal("old captain car retained after transfer")
	}
	call(b, "teamLeave", nil)
	view, _ = e.TeamPveLobbyView(shared, a)
	if view.FightTeam.GiantList[1].PlayerID != 0 || view.FightTeam.PetList[0].PlayerID != 0 || view.FightTeam.PloyList[0].PlayerID != 0 || view.FightTeam.GiantList[0].PlayerID != a.ID {
		t.Fatal("departed member remained selected", view.FightTeam)
	}
}

func TestTeamPveEmbattleTransactionFailureRollsBackSelectionAndReopens(t *testing.T) {
	e := teamPveTestEngine(t)
	dir := t.TempDir()
	open := func() *storage.Store {
		t.Helper()
		var s *storage.Store
		var err error
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			s, err = storage.OpenConfig(path)
		} else {
			s, err = storage.New(dir)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer s.Close()
	nonce := time.Now().UnixNano()
	account := fmt.Sprintf("team-formation-rollback-%d", nonce)
	world := fmt.Sprintf("\x00system/team-formation-rollback-%d", nonce)
	inits := map[string]func() *storage.Role{account: func() *storage.Role { return teamPveTestRole(t, e, nonce%1000000000+1000, account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000301, Account: world, Attributes: map[string]any{}}
	}}
	input := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
	_, err := s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		if _, err := e.TeamPveLobbyCommand(rs[world], rs[account], rs, "teamCreate", gameconfig.Row{"teamName": "回滚编队"}); err != nil {
			return err
		}
		input.Giants[0] = TeamPveGiant{PlayerID: rs[account].ID, Tid: 102001}
		_, err := e.TeamPveLobbyCommand(rs[world], rs[account], rs, "embattle", gameconfig.Row{"formation": input})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.LoadOrCreate(world, inits[world])
	if err != nil {
		t.Fatal(err)
	}
	snapshot := string(before.Data[TeamPveLobbyKey])
	injected := errors.New("injected after real formation update")
	_, err = s.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		input.Giants[0] = TeamPveGiant{}
		if _, err := e.TeamPveLobbyCommand(rs[world], rs[account], rs, "embattle", gameconfig.Row{"formation": input}); err != nil {
			return err
		}
		rs[account].Set(13112, 999999)
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal("injected failure lost", err)
	}
	reopened := open()
	defer reopened.Close()
	got, err := reopened.LoadOrCreate(world, inits[world])
	if err != nil {
		t.Fatal(err)
	}
	actor, err := reopened.LoadOrCreate(account, inits[account])
	if err != nil {
		t.Fatal(err)
	}
	view, err := e.TeamPveLobbyView(got, actor)
	if err != nil || view == nil || view.FightTeam == nil || view.FightTeam.GiantList[0].PlayerID != actor.ID || string(got.Data[TeamPveLobbyKey]) != snapshot || Get(actor, 13112) == 999999 {
		t.Fatal("failed transaction persisted cleared selection or actor assets", view, err)
	}
}

func TestTeamPveEmbattlePerPlayerLimitsSlotsAndUnsupportedBranches(t *testing.T) {
	e := teamPveTestEngine(t)
	a := teamPveTestRole(t, e, 41, "team-formation-limit")
	shared := &storage.Role{ID: 9000000000301, Account: "\x00system/team-formation-limit", Attributes: map[string]any{}}
	roles := map[string]*storage.Role{a.Account: a, shared.Account: shared}
	for i, row := range e.Config.Tables["Giant"] {
		if i == 11 {
			break
		}
		a.Set(Key(1022, row.N("tid")), 1)
		a.Set(Key(2022, row.N("tid")), 1)
	}
	if err := e.Sync(a); err != nil {
		t.Fatal(err)
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "teamCreate", gameconfig.Row{"teamName": "限额验证"}); err != nil {
		t.Fatal(err)
	}
	input := TeamPveFormationInput{Giants: make([]TeamPveGiant, 25), Pets: make([]TeamPvePet, 3), Ploys: make([]TeamPvePloy, 3)}
	for i, row := range e.Config.Tables["Giant"] {
		if i == 11 {
			break
		}
		input.Giants[i] = TeamPveGiant{PlayerID: a.ID, Tid: row.N("tid")}
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": input}); !IsRefusal(err) {
		t.Fatal("per-player 10 giant cap not enforced", err)
	}
	input.Giants[10] = TeamPveGiant{}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": input}); err != nil {
		t.Fatal("10 actual owned giants refused", err)
	}
	input.Giants = input.Giants[:24]
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": input}); !IsRefusal(err) {
		t.Fatal("invalid formation size accepted", err)
	}
	input.Giants = make([]TeamPveGiant, 25)
	for _, row := range e.Config.Tables["Pet"] {
		if row.B("holy") {
			input.Pets[0] = TeamPvePet{PlayerID: a.ID, PetTid: row.N("tid")}
			break
		}
	}
	if input.Pets[0].PetTid == 0 {
		t.Fatal("original holy pet missing")
	}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": input}); !IsRefusal(err) {
		t.Fatal("unsupported holy formation silently accepted", err)
	}
	input.Pets[0] = TeamPvePet{}
	input.Giants[0] = TeamPveGiant{Tid: 102001}
	if _, err := e.TeamPveLobbyCommand(shared, a, roles, "embattle", gameconfig.Row{"formation": input}); !IsRefusal(err) {
		t.Fatal("partial empty identity accepted", err)
	}
}
