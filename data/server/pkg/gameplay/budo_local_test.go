package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestBudoLocalProductionRegistrationScheduleAndReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	begin, _, _ := e.activityPeriod()
	dir := t.TempDir()
	st, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	world := "\x00test-budo-generated"
	worldInit := func() *storage.Role { return &storage.Role{ID: 9000000000864, Account: world} }
	actors := []*storage.Role{}
	for i := int64(1); i <= 8; i++ {
		r := teamPveTestRole(t, e, 700+i, fmt.Sprintf("budo-generated-%d", i))
		r.Set(Key(2004, 5070), 1)
		r.Set(Key(1024, 1), 102001)
		r.Set(Key(10022, 102001), i*1000)
		if err = e.Sync(r); err != nil {
			t.Fatal(err)
		}
		_, err = st.TransactionMany(map[string]func() *storage.Role{world: worldInit, r.Account: func() *storage.Role { return r }}, func(rs map[string]*storage.Role) error {
			_, er := e.BudoLocal(rs[world], rs[r.Account], "enter", gameconfig.Row{"activityId": BudoActivityID})
			return er
		})
		if err != nil {
			t.Fatal("registration", err)
		}
		actors = append(actors, r)
	}
	now = time.Unix(budoRoundEnd(begin, 6)+1, 0)
	actor := actors[0]
	_, err = st.TransactionMany(map[string]func() *storage.Role{world: worldInit, actor.Account: func() *storage.Role { return actor }}, func(rs map[string]*storage.Role) error {
		_, er := e.BudoLocal(rs[world], rs[actor.Account], "finalEnter", gameconfig.Row{"activityId": BudoActivityID})
		return er
	})
	if err != nil {
		t.Fatal("advance", err)
	}
	w, err := st.LoadOrCreate(world, worldInit)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[BudoLocalTournament](w, BudoLocalKey)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Frozen || len(p.Matches) != 63 || len(p.Replays) != 7 {
		t.Fatalf("unexpected generated bracket: matches=%d replay=%d", len(p.Matches), len(p.Replays))
	}
	champ, err := e.BudoChampions(w, actor, BudoActivityID, p.Session)
	if err != nil || len(champ.Champion) != 1 {
		t.Fatal(champ, err)
	}
	archive, err := readPrivate[BudoFightArchive](w, BudoFightArchiveKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Matches) != 7 {
		t.Fatal("real combat archive count", len(archive.Matches))
	}
	match := archive.Matches[0]
	if _, err = e.BudoArchivedFight(w, actor, BudoActivityID, match.Area, match.Branch, match.Round, match.Session); err != nil {
		t.Fatal("consumer fight query", err)
	}
	for id, result := range p.Replays {
		if len(id) != 69 || result.Report == "" {
			t.Fatal("invalid replay")
		}
		if _, err = e.BudoLocalReplay(w, actor, id); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	st, err = storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w, err = st.LoadOrCreate(world, worldInit)
	if err != nil {
		t.Fatal(err)
	}
	before := string(w.Data[BudoLocalKey])
	_, err = st.TransactionMany(map[string]func() *storage.Role{world: worldInit, actor.Account: func() *storage.Role { return actor }}, func(rs map[string]*storage.Role) error {
		_, er := e.BudoLocal(rs[world], rs[actor.Account], "finalEnter", gameconfig.Row{"activityId": BudoActivityID})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	w, _ = st.LoadOrCreate(world, worldInit)
	if before != string(w.Data[BudoLocalKey]) {
		t.Fatal("repeated advancement changed frozen outcomes")
	}
}
