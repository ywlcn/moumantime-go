package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestTeamWestLandMarkOwnershipPersistenceAndConsumer(t *testing.T) {
	e := teamPveTestEngine(t)
	rules := TeamWestLandMarkRules{Begin: e.Sec() - 100, End: e.Sec() + 3600}
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial := map[string]func() *storage.Role{
		"mark-owner": func() *storage.Role {
			r := &storage.Role{ID: 1, Account: "mark-owner", Attributes: map[string]any{}}
			r.Set(Key(2004, 8030), 1)
			return r
		},
		"mark-teammate": func() *storage.Role {
			r := &storage.Role{ID: 2, Account: "mark-teammate", Attributes: map[string]any{}}
			r.Set(Key(2004, 8030), 1)
			return r
		},
		"mark-world": func() *storage.Role {
			r := &storage.Role{ID: 900001, Account: "mark-world", Attributes: map[string]any{}}
			state := TeamWestLandExploreState{Begin: rules.Begin, Teams: map[int64]*TeamWestLandExploreTeam{1: {Members: map[int64]string{1: "mark-owner", 2: "mark-teammate"}, CurrentChapter: 1, Points: map[int64]gameconfig.Row{1: {"pointId": int64(1), "status": int64(2), "eventId": int64(1), "belongPlayerId": int64(1), "monster": map[string]any{"finderId": int64(1), "marked": false, "killed": false, "leftHp": int64(50), "maxHp": int64(100), "eventId": int64(1), "finderAttacked": false}}}}}}
			if err := writePrivate(r, "teamWestLand:explore:867", state); err != nil {
				panic(err)
			}
			return r
		},
	}
	call := func(account string, chapter, point int64) (any, error) {
		var out any
		_, er := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.TeamWestLandMarkMonster(rs["mark-world"], rs[account], rules, gameconfig.Row{"activityId": int64(867), "chapterId": chapter, "pointId": point})
			return er
		})
		return out, er
	}
	if _, err := call("mark-teammate", 1, 1); !IsRefusal(err) {
		t.Fatal("teammate marked foreign discovery", err)
	}
	if _, err := call("mark-owner", 2, 1); !IsRefusal(err) {
		t.Fatal("wrong chapter accepted", err)
	}
	if _, err := call("mark-owner", 1, 2); !IsRefusal(err) {
		t.Fatal("fabricated point accepted", err)
	}
	out, err := call("mark-owner", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(out)
	fixture, err := os.ReadFile("../../testdata/team-west-land-mark.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected any
	if err = json.Unmarshal(fixture, &expected); err != nil {
		t.Fatal(err)
	}
	canonical, _ := json.Marshal(expected)
	if string(wire) != string(canonical) {
		t.Fatalf("native point changed: %s", wire)
	}
	if _, err := call("mark-owner", 1, 1); !IsRefusal(err) {
		t.Fatal("duplicate marking accepted", err)
	}
	r, err := s.LoadOrCreate("mark-world", initial["mark-world"])
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[TeamWestLandExploreState](r, "teamWestLand:explore:867")
	if err != nil {
		t.Fatal(err)
	}
	monster := gameconfig.Row(p.Teams[1].Points[1]["monster"].(map[string]any))
	if !monster.B("marked") || monster.B("finderAttacked") || monster.N("leftHp") != 50 {
		t.Fatal("mark altered combat", monster)
	}
	member, err := s.LoadOrCreate("mark-owner", initial["mark-owner"])
	if err != nil || len(member.Attributes) != 1 {
		t.Fatal("mark altered actor assets", err)
	}
}

func TestTeamWestLandMarkMySQLConcurrentRequest(t *testing.T) {
	file := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL configuration not supplied")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("cannot read isolated configuration")
	}
	var safe struct {
		Database string `json:"mysql_database"`
		Address  string `json:"mysql_address"`
	}
	if json.Unmarshal(b, &safe) != nil || safe.Database != "multiplayer_verify" || safe.Address != "127.0.0.1:33307" {
		t.Fatal("refusing non-isolated database")
	}
	e := teamPveTestEngine(t)
	rules := TeamWestLandMarkRules{Begin: e.Sec() - 100, End: e.Sec() + 3600}
	prefix := fmt.Sprintf("stage2-b-west-land-%d", time.Now().UnixNano())
	owner, world := prefix+"/owner", prefix+"/world"
	fixture, err := os.ReadFile("../../testdata/team-west-land-mark.json")
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Point gameconfig.Row `json:"point"`
	}
	if err = json.Unmarshal(fixture, &response); err != nil {
		t.Fatal(err)
	}
	response.Point["monster"].(map[string]any)["marked"] = false
	initial := map[string]func() *storage.Role{
		owner: func() *storage.Role {
			r := &storage.Role{ID: 1, Account: owner, Attributes: map[string]any{}}
			r.Set(Key(2004, 8030), 1)
			return r
		},
		world: func() *storage.Role {
			r := &storage.Role{ID: 900001, Account: world, Attributes: map[string]any{}}
			p := TeamWestLandExploreState{Begin: rules.Begin, Teams: map[int64]*TeamWestLandExploreTeam{1: {Members: map[int64]string{1: owner}, CurrentChapter: 1, Points: map[int64]gameconfig.Row{1: response.Point}}}}
			if err := writePrivate(r, "teamWestLand:explore:867", p); err != nil {
				panic(err)
			}
			return r
		},
	}
	s, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s2, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := s
			if i%2 == 1 {
				store = s2
			}
			_, err := store.TransactionMany(initial, func(rs map[string]*storage.Role) error {
				_, er := e.TeamWestLandMarkMonster(rs[world], rs[owner], rules, gameconfig.Row{"activityId": int64(867), "chapterId": int64(1), "pointId": int64(1)})
				return er
			})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success, refused := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if IsRefusal(err) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || refused != 7 {
		t.Fatalf("mark commits/refusals %d/%d", success, refused)
	}
	s3, err := storage.OpenConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close()
	r, err := s3.LoadOrCreate(world, initial[world])
	if err != nil {
		t.Fatal(err)
	}
	p, err := readPrivate[TeamWestLandExploreState](r, "teamWestLand:explore:867")
	if err != nil {
		t.Fatal(err)
	}
	monster := gameconfig.Row(p.Teams[1].Points[1]["monster"].(map[string]any))
	if !monster.B("marked") || monster.B("finderAttacked") || monster.N("leftHp") != 50 {
		t.Fatal("mark altered combat", monster)
	}
	t.Log("isolated MySQL: two stores, eight marks, one commit; reopened point retains HP and attack eligibility")
}
