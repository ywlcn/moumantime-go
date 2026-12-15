package gameplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSkyBattleRosterDurable(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start+25*3600, 0)
	e.Now = func() time.Time { return now }
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var err error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, err = storage.OpenConfig(c)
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
	prefix := fmt.Sprintf("sky-fight-%d", time.Now().UnixNano())
	world := prefix + "world"
	base := time.Now().UnixNano() % 1000000000000 * 10
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: base + 99, Account: world, Attributes: map[string]any{}}
	}}
	accounts := []string{}
	ids := []int64{}
	for i := 0; i < 6; i++ {
		acc := fmt.Sprintf("%s-%d", prefix, i)
		r := teamPveTestRole(t, e, base+int64(i), acc)
		r.Set(Key(2004, 8029), 1)
		r.Set(Key(1024, 1), 102001)
		if i%2 == 0 {
			r.Set(Key(2022, 102001), 30)
		}
		makers[acc] = func() *storage.Role { return r }
		accounts = append(accounts, acc)
		ids = append(ids, r.ID)
	}
	var own, target int64
	_, err := a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i := 0; i < 2; i++ {
			v, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[i]], "createTeam", gameconfig.Row{"activityId": 805, "teamName": fmt.Sprintf("wheel%d", i)})
			if er != nil {
				return er
			}
			id := gameconfig.Number(v.(map[string]any)["team"].(map[string]any)["teamId"])
			if i == 0 {
				own = id
			} else {
				target = id
			}
		}
		for i := 2; i < 6; i++ {
			id := own
			if i%2 == 1 {
				id = target
			}
			if _, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[i]], "applyJoin", gameconfig.Row{"activityId": 805, "teamId": id}); er != nil {
				return er
			}
			if _, _, er := e.SkyBattleTeamCommand(rs[world], rs[accounts[i%2]], "agreeJoin", gameconfig.Row{"activityId": 805, "applyPlayerId": ids[i], "agree": true}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i := 0; i < 2; i++ {
			if _, er := e.SkyBattlePresenceCommand(rs[world], rs[accounts[i]], "enterRoom", gameconfig.Row{"activityId": 805, "zoneId": 0, "targetTeamId": 0}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pointBefore, _ := a.LoadOrCreate(world, makers[world])
	pointRaw, _ := json.Marshal(pointBefore.Data)
	now = time.Unix(start+4*86400+100, 0)
	if _, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SkyBattlePresenceCommand(rs[world], rs[accounts[0]], "enterRoom", gameconfig.Row{"activityId": 805})
		return er
	}); err != nil {
		t.Fatal("prepare entry rejected", err)
	}
	now = time.Unix(start+4*86400+3601, 0)
	if _, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for i := 0; i < 2; i++ {
			v, er := e.SkyBattlePresenceCommand(rs[world], rs[accounts[i]], "enterRoom", gameconfig.Row{"activityId": 805, "zoneId": 0, "targetTeamId": 0})
			if er != nil {
				return er
			}
			if v.(map[string]any)["timeId"] != int64(5) {
				t.Fatal("wrong session", v)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	forced := errors.New("forced battle rollback")
	fight := func(s *storage.Store, index int, abort bool) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var e1 error
			out, _, _, e1 = e.SkyBattleFight(rs[world], rs[accounts[index]], rs, 805, target)
			if e1 != nil {
				return e1
			}
			if abort {
				return forced
			}
			return nil
		})
		return out, er
	}
	if _, err = fight(a, 2, false); !IsRefusal(err) {
		t.Fatal("noncontroller", err)
	}
	if _, err = fight(a, 0, true); !errors.Is(err, forced) {
		t.Fatal("rollback", err)
	}
	w, _ := b.LoadOrCreate(world, makers[world])
	state, err := e.skyBattleCombat(w)
	if err != nil || len(state.Reports) != 0 || state.Sequence != 0 {
		t.Fatal("battle rollback leaked", err, state)
	}
	var wg sync.WaitGroup
	var won atomic.Int64
	var mu sync.Mutex
	var result any
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if i%2 == 1 {
				s = b
			}
			v, er := fight(s, 0, false)
			if er == nil {
				won.Add(1)
				mu.Lock()
				result = v
				mu.Unlock()
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatal("duplicate battle", won.Load())
	}
	row := result.(map[string]any)
	if row["win"] != true {
		t.Fatal("stronger actual formation did not win", row)
	}
	reportIDs := row["reportIds"].([]string)
	if len(reportIDs) < 3 || len(reportIDs) > 5 {
		t.Fatal("not actual 3v3 wheel", reportIDs)
	}
	w, _ = b.LoadOrCreate(world, makers[world])
	actor, _ := b.LoadOrCreate(accounts[0], makers[accounts[0]])
	for _, id := range reportIDs {
		data, er := e.SkyBattleCombatReplay(w, actor, id)
		if er != nil {
			t.Fatal(er)
		}
		raw, _ := json.Marshal(data)
		if len(raw) < 1000 {
			t.Fatal("empty replay")
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.SkyBattleReports(rs[world], rs[accounts[0]], "battleReport", gameconfig.Row{"activityId": 805}, nil, false)
		if er != nil {
			return er
		}
		if v.(map[string]any)["unreadCount"] != int64(1) {
			t.Fatal(v)
		}
		v, er = e.SkyBattleReports(rs[world], rs[accounts[0]], "markBattleReportRead", gameconfig.Row{"activityId": 805}, []int64{gameconfig.Number(row["time"])}, false)
		if er != nil {
			return er
		}
		if v.(map[string]any)["unreadCount"] != int64(0) {
			t.Fatal(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(21 * time.Second)
	if _, err = fight(a, 0, false); err != nil {
		t.Fatal("second legal fight", err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.SkyBattlePresenceCommand(rs[world], rs[accounts[0]], "enterRoom", gameconfig.Row{"activityId": 805, "zoneId": 0, "targetTeamId": 0})
		if er != nil {
			return er
		}
		view := v.(map[string]any)
		if view["floor"] != int64(2) || len(view["otherTeams"].([]any)) != 0 {
			t.Fatal("actual two wins did not change floor view", view)
		}
		if _, _, _, _, er = e.SkyBattleMove(rs[world], rs[accounts[0]], 805, 350, 800, now.UnixMilli(), false); !IsRefusal(er) {
			t.Fatal("moving during fight", er)
		}
		p, _ := e.skyBattlePresence(rs[world])
		notice := SkyBattleFightNotice{Engine: e, World: world, Recipient: ids[0], Period: p.Period, Room: p.Players[ids[0]].Room, Stamp: gameconfig.Number(row["time"])}
		if code, _, er := notice.Refresh(rs[world]); er != nil || code != 2760121 {
			t.Fatal("notice refresh", code, er)
		}
		if _, er = e.SkyBattlePresenceCommand(rs[world], rs[accounts[0]], "leave", gameconfig.Row{"activityId": 805}); er != nil {
			return er
		}
		if code, _, er := notice.Refresh(rs[world]); er != nil || code != 0 {
			t.Fatal("notice leaked after leave", code, er)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if b != a {
		b.Close()
	}
	a.Close()
	c := open()
	defer c.Close()
	w, err = c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	state, err = e.skyBattleCombat(w)
	if err != nil || len(state.Reports) != 2 {
		t.Fatal("reopen", err, state)
	}
	if !state.Reports[0].Read[ids[0]] || state.Reports[0].Read[ids[1]] {
		t.Fatal("read isolation")
	}
	var pointMap map[string]json.RawMessage
	_ = json.Unmarshal(pointRaw, &pointMap)
	for key, want := range pointMap {
		got, _ := json.Marshal(w.Data[key])
		if string(got) != string(want) {
			t.Fatal("points state changed", key)
		}
	}
	now = time.Unix(start+5*86400, 0)
	claim := func(abort bool) (any, error) {
		var out any
		_, er := c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, er = e.SkyBattleFinalSettle(rs[world], rs[accounts[0]], gameconfig.Row{"activityId": 805, "timeId": 5})
			if er != nil {
				return er
			}
			if abort {
				return forced
			}
			return nil
		})
		return out, er
	}
	if _, er := claim(true); !errors.Is(er, forced) {
		t.Fatal("final settlement rollback", er)
	}
	w, err = c.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	if archive, _ := readPrivate[[]SkyBattleChampion](w, skyBattleChampionsKey); len(archive) != 0 {
		t.Fatal("rolled back champion leaked")
	}
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, er := claim(false); er != nil {
				t.Error(er)
			}
		}()
	}
	wg.Wait()
	final, er := claim(false)
	if er != nil || final.(map[string]any)["mySettleRank"] != int64(1) {
		t.Fatal("real winner final", final, er)
	}
	if _, er = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if Get(rs[accounts[0]], Key(13005, 179001)) != 8 {
			t.Fatal("final duplicated grant")
		}
		v, er := e.SkyBattleFinalSettle(rs[world], rs[accounts[1]], gameconfig.Row{"activityId": 805, "timeId": 5})
		if er != nil {
			return er
		}
		if v.(map[string]any)["mySettleRank"] != int64(2) || Get(rs[accounts[1]], Key(13005, 179001)) != 7 {
			t.Fatal("loser rank/award", v)
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	c.Close()
	d := open()
	defer d.Close()
	if _, er = d.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		archive, er := readPrivate[[]SkyBattleChampion](rs[world], skyBattleChampionsKey)
		if er != nil {
			return er
		}
		if len(archive) != 1 || archive[0].Team.ID != own {
			t.Fatal("durable real champion missing", archive)
		}
		if er = e.SkyBattleDisplayAck(rs[accounts[0]], Key(9329, 805), 5); er != nil {
			return er
		}
		_, er = e.SkyBattleFinalSettle(rs[world], rs[accounts[0]], gameconfig.Row{"activityId": 805, "timeId": 5})
		if Get(rs[accounts[0]], Key(13005, 179001)) != 8 {
			t.Fatal("reopen repeated reward")
		}
		return er
	}); er != nil {
		t.Fatal(er)
	}

	voter := accounts[1]
	var before int64
	if _, er = d.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		before = Get(rs[voter], Key(13005, 101000))
		v, er := e.SkyBattleRoster(rs[world], rs[voter], 805, 0)
		if er != nil {
			return er
		}
		if len(v.(map[string]any)["sessionList"].([]any)) != 1 {
			t.Fatal("missing roster", v)
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	claimVote := func(st *storage.Store, abort bool) error {
		_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, er := e.SkyBattleWorship(rs[world], rs[voter], 805)
			if er != nil {
				return er
			}
			if abort {
				return forced
			}
			return nil
		})
		return er
	}
	if er = claimVote(d, true); !errors.Is(er, forced) {
		t.Fatal("vote rollback", er)
	}
	second := d
	if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" {
		second = open()
	}
	defer second.Close()
	var votes atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := d
			if i%2 != 0 {
				st = second
			}
			er := claimVote(st, false)
			if er == nil {
				votes.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if votes.Load() != 1 {
		t.Fatal("duplicate vote", votes.Load())
	}
	d.Close()
	second.Close()
	reopen := open()
	defer reopen.Close()
	if _, er = reopen.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if Get(rs[voter], Key(13005, 101000)) != before+1 {
			t.Fatal("vote reward not exactly once", Get(rs[voter], Key(13005, 101000)), before)
		}
		if er := e.SkyBattleWorshipProject(rs[voter]); er != nil {
			return er
		}
		if Get(rs[voter], 2329) != 1 {
			t.Fatal("reopen vote projection")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	now = now.Add(24 * time.Hour)
	if er = claimVote(reopen, false); er != nil {
		t.Fatal("new day vote", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.SkyBattleCombatReplay(w, actor, reportIDs[0]); !IsRefusal(err) {
		t.Fatal("old-period report", err)
	}
}
