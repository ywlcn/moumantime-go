package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestYanFireJungleLateArrivalOfflineMatchesPolling(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	period, _, _ := e.activityPeriod()
	front := int64(0)
	for _, r := range cfg.Tables["YanFireCity"] {
		if r.N("type") == 9 {
			front = r.N("tid")
			break
		}
	}
	makeBattle := func() *YanFireBattle {
		w := &storage.Role{Account: "jungle-clock", Attributes: map[string]any{}}
		b, err := e.yanFireBattle(w, period)
		if err != nil {
			t.Fatal(err)
		}
		for id := int64(1); id <= 2; id++ {
			home := cfg.Get("YanFireCamp", id).N("born_city")
			arrive := now.UnixMilli() + 1000 + (id-1)*120000
			b.Players[fmt.Sprint(id)] = &YanFirePlayer{ID: id, Camp: id, Level: 1, Entered: now.Unix(), ReserveLast: now.Unix(), ReserveCap: 1000, Max: map[int64]int64{1: 100}, Teams: map[int64]*YanFireTeam{1: {PlayerID: id, Camp: id, SoldierType: 1, TeamID: id*10 + 1, Count: 100, Power: 1, CurTile: home, FinalTile: front, EndMS: arrive, ArriveMS: arrive}}}
		}
		return b
	}
	offline, polled := makeBattle(), makeBattle()
	start := now
	now = start.Add(61 * time.Second)
	e.yanFireSettle(polled)
	e.yanFireCombatTick(polled)
	now = start.Add(181 * time.Second)
	e.yanFireSettle(polled)
	e.yanFireCombatTick(polled)
	e.yanFireSettle(offline)
	e.yanFireCombatTick(offline)
	if yanFireCombat(offline).Scores[1] <= 0 || yanFireCombat(offline).Scores[2] != 0 {
		t.Fatal("late arrival earned prearrival merit")
	}
	a, _ := json.Marshal(offline)
	b, _ := json.Marshal(polled)
	if string(a) != string(b) {
		t.Fatalf("offline and polling diverged\noffline=%s\npolled=%s", a, b)
	}
}

func TestYanFireJungleActualCombatClaims(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC) // first battle second, UTC+8 34h.
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	dir := t.TempDir()
	open := func() *storage.Store {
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
	a := open()
	defer a.Close()
	b := a
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		b = open()
		defer b.Close()
	}
	prefix := fmt.Sprintf("yan-jungle-%d", time.Now().UnixNano())
	world, account := prefix+"-world", prefix+"-actor"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	if giant == 0 {
		t.Fatal("no actual giant")
	}
	initial := map[string]func() *storage.Role{account: func() *storage.Role {
		r := &storage.Role{ID: 101, Account: account, Attributes: map[string]any{}}
		r.Set(Key(2004, 5038), 1)
		r.Set(Key(1022, giant), 1)
		r.Set(Key(52099, giant), 100000000)
		return r
	}, world: func() *storage.Role {
		r := &storage.Role{ID: 102, Account: world, Attributes: map[string]any{}}
		_ = writePrivate(r, "unions", &UnionRegistry{Guilds: map[int64]*UnionData{101: {ID: 101, Leader: 101, Members: map[int64]UnionMember{101: {ID: 101, Account: account, Job: 1}}}}})
		return r
	}}
	call := func(s *storage.Store, op string, args YanFireBattleArgs) (any, error) {
		args.ActivityID = YanFireActivityID
		var out any
		_, err := s.TransactionMany(initial, func(roles map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireBattleCommand(roles[world], roles[account], op, args)
			return err
		})
		return out, err
	}
	if _, err = call(a, "enter", YanFireBattleArgs{}); err != nil {
		t.Fatal(err)
	}
	command := func(s *storage.Store, op string, index int64, fail error) (any, error) {
		var out any
		_, err := s.TransactionMany(initial, func(rs map[string]*storage.Role) error {
			var err error
			out, err = e.YanFireJungleCommand(rs[world], rs[account], op, 813, index)
			if err != nil {
				return err
			}
			return fail
		})
		return out, err
	}
	if _, err = command(a, "settleJungleReward", 1, nil); !IsRefusal(err) {
		t.Fatal("reward without combat", err)
	}
	wr, err := a.LoadOrCreate(world, initial[world])
	if err != nil {
		t.Fatal(err)
	}
	roster, err := e.yanFireWorld(wr)
	if err != nil {
		t.Fatal(err)
	}
	battle, err := e.yanFireBattle(wr, roster.Period)
	if err != nil {
		t.Fatal(err)
	}
	p := battle.Players[account]
	var path []int64
	front := int64(0)
	for _, row := range cfg.Tables["YanFireCity"] {
		id := row.N("tid")
		if row.N("type") == 9 {
			candidate, er := e.yanFireAutoPath(battle, p, id%10000)
			if er == nil {
				path = append(candidate, id)
				front = id
				break
			}
		}
	}
	if front == 0 {
		t.Fatal("no real reachable jungle front")
	}
	now = now.Add(2 * time.Second)
	if _, err = call(a, "summon", YanFireBattleArgs{Summons: map[int64]int64{1: 200}}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, "move", YanFireBattleArgs{SoldierType: 1, Path: path, HomePath: path}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Duration(len(path)+61) * time.Second)
	out, err := command(a, "getJungleRank", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	ranks := out.(map[string]any)["campScoreList"].([]any)
	scored := false
	for _, entry := range ranks {
		v := entry.(map[string]any)
		if v["campId"] == p.Camp && v["campScore"].(int64) > 0 {
			scored = true
		}
	}
	if !scored {
		t.Fatal("no true NPC loss score")
	}
	out, err = command(a, "getJungleRecord", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.(map[string]any)["jungleRecordList"].([]any)) != 1 {
		t.Fatal("missing actual jungle record")
	}
	actor, err := a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	before := Get(actor, Key(13005, 101000))
	fail := errors.New("jungle claim rollback")
	if _, err = command(a, "settleJungleReward", 1, fail); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			_, err := command(s, "settleJungleReward", 1, nil)
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !IsRefusal(err) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatal("claim duplication", wins)
	}
	actor, err = a.LoadOrCreate(account, initial[account])
	if err != nil {
		t.Fatal(err)
	}
	if Get(actor, Key(13005, 101000)) != before+10 || Get(actor, 46195) != 1 || Get(actor, 60195) != 1 {
		t.Fatal("jungle award or projection missing")
	}
	a.Close()
	a = open()
	defer a.Close()
	if _, err = command(a, "settleJungleReward", 1, nil); !IsRefusal(err) {
		t.Fatal("reopened replay accepted", err)
	}
	if _, err = call(a, "move", YanFireBattleArgs{SoldierType: 1, Path: path, HomePath: path}); !IsRefusal(err) {
		t.Fatal("closed jungle still marchable", err)
	}
}
