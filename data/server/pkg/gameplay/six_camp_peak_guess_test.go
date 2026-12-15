package gameplay

import (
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

func TestSixCampPeakGuessConcurrentReopen(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	start, _, _ := e.activityPeriod()
	dir := t.TempDir()
	open := func() *storage.Store {
		var s *storage.Store
		var er error
		if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
			s, er = storage.OpenConfig(c)
		} else {
			s, er = storage.New(dir)
		}
		if er != nil {
			t.Fatal(er)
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
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("peak-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-%d-one", stamp), fmt.Sprintf("peak-%d-two", stamp), fmt.Sprintf("peak-%d-late", stamp)}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for i, acc := range accounts {
		makers[acc] = func() *storage.Role {
			r := &storage.Role{ID: stamp/1000 + int64(i), Account: acc, Attributes: map[string]any{}}
			r.Set(Key(2004, 1034), 1)
			r.Set(1061, int64(120+i))
			return r
		}
	}
	tx := func(s *storage.Store, f func(map[string]*storage.Role) error) error {
		_, er := s.TransactionMany(makers, f)
		return er
	}
	if err = tx(a, func(rs map[string]*storage.Role) error {
		return writePrivate(rs[world], "unions", &UnionRegistry{Guilds: map[int64]*UnionData{71: {ID: 71, Name: "Real A", BuildValue: 20, Leader: rs[accounts[0]].ID, Members: map[int64]UnionMember{rs[accounts[0]].ID: {ID: rs[accounts[0]].ID, Account: accounts[0]}}}, 72: {ID: 72, Name: "Real B", BuildValue: 30, Leader: rs[accounts[1]].ID, Members: map[int64]UnionMember{rs[accounts[1]].ID: {ID: rs[accounts[1]].ID, Account: accounts[1]}}}}})
	}); err != nil {
		t.Fatal(err)
	}

	now = time.Unix(start+24*3600, 0)
	if er := tx(a, func(rs map[string]*storage.Role) error {
		u, er := ReadUnions(rs[world])
		if er != nil {
			return er
		}
		r := rs[accounts[2]]
		u.Guilds[73] = &UnionData{ID: 73, Name: "Real C", Leader: r.ID, Members: map[int64]UnionMember{r.ID: {ID: r.ID, Account: r.Account}}}
		if er = writePrivate(rs[world], "unions", u); er != nil {
			return er
		}
		for _, acc := range accounts {
			rs[acc].Set(7001, acc)
			if _, er = e.SixCampPeakMapCommand(rs[world], rs[acc], nil, "enter", gameconfig.Row{"activityId": 815, "floorId": 10000, "groupId": 1}); er != nil {
				return er
			}
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	// Explicit non-default frozen source-server fixture.
	if er := tx(a, func(rs map[string]*storage.Role) error {
		st, er := readPrivate[*SixCampPeakWorld](rs[world], "six-camp-peak:world")
		if er != nil {
			return er
		}
		for i := range st.Candidates {
			st.Candidates[i].ServerID = st.Candidates[i].UnionID + 900
		}
		return writePrivate(rs[world], "six-camp-peak:world", st)
	}); er != nil {
		t.Fatal(er)
	}
	args := gameconfig.Row{"activityId": 815, "unionIdArr": []any{int64(71), int64(72), int64(73)}}
	call := func(st *storage.Store, op string, args gameconfig.Row, abort bool) error {
		return tx(st, func(rs map[string]*storage.Role) error {
			_, er := e.SixCampPeakGuessCommand(rs[world], rs[accounts[0]], op, args)
			if er != nil {
				return er
			}
			if abort {
				return errors.New("rollback")
			}
			return nil
		})
	}
	if er := call(a, "guessSelect", args, true); er == nil {
		t.Fatal("rollback missing")
	}
	if er := tx(b, func(rs map[string]*storage.Role) error {
		if len(rs[world].Data["six-camp-peak:guesses"]) != 0 {
			return errors.New("choice rollback leaked")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
	if er := call(a, "guessSelect", args, false); er != nil {
		t.Fatal(er)
	}
	changed := gameconfig.Row{"activityId": 815, "unionIdArr": []any{int64(72), int64(71), int64(73)}}
	if er := call(a, "guessSelect", changed, false); er != nil {
		t.Fatal(er)
	}
	if er := call(a, "guessSelect", args, false); er != nil {
		t.Fatal(er)
	}
	if er := call(a, "guessSelect", gameconfig.Row{"activityId": 815, "unionIdArr": []any{int64(71), int64(71), int64(73)}}, false); !IsRefusal(er) {
		t.Fatal("duplicate choice", er)
	}
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakGuessCommand(rs[world], rs[accounts[1]], "guessSelect", gameconfig.Row{"activityId": 815, "unionIdArr": []any{int64(72), int64(73), int64(71)}})
		return er
	}); er != nil {
		t.Fatal(er)
	}
	now = time.Unix(start+26*3600, 0)
	if er := call(a, "guessSelect", changed, false); !IsRefusal(er) {
		t.Fatal("late edit", er)
	}
	now = time.Unix(start+144*3600+60, 0)
	if er := call(a, "getGuessReward", gameconfig.Row{"activityId": 815}, false); !IsRefusal(er) {
		t.Fatal("settle-boundary grant", er)
	}
	now = time.Unix(start+144*3600+61, 0)
	if er := tx(a, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampPeakGuessCommand(rs[world], rs[accounts[1]], "getGuessReward", gameconfig.Row{"activityId": 815})
		return er
	}); !IsRefusal(er) {
		t.Fatal("losing prediction rewarded", er)
	}
	if er := call(a, "getGuessReward", gameconfig.Row{"activityId": 815}, true); er == nil {
		t.Fatal("reward rollback missing")
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if i%2 == 1 {
				st = b
			}
			er := call(st, "getGuessReward", gameconfig.Row{"activityId": 815}, false)
			if er == nil {
				wins.Add(1)
			} else if !IsRefusal(er) {
				t.Error(er)
			}
		}(i)
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("duplicate reward", wins.Load())
	}
	c := open()
	defer c.Close()
	if er := call(c, "getGuessReward", gameconfig.Row{"activityId": 815}, false); !IsRefusal(er) {
		t.Fatal("reopen replay", er)
	}
	if er := tx(c, func(rs map[string]*storage.Role) error {
		out, er := e.SixCampPeakGuessCommand(rs[world], rs[accounts[0]], "getGuessData", gameconfig.Row{"activityId": 815})
		if er != nil {
			return er
		}
		data := out.(map[string]any)
		for _, raw := range data["infoList"].([]any) {
			r := raw.(map[string]any)["unionInfo"].(map[string]any)
			if r["serverId"] != r["unionId"].(int64)+900 {
				return errors.New("union source server replaced")
			}
		}
		if data["rewardParam"] != int64(3) || data["receiveReward"] != true || Get(rs[accounts[0]], Key(13005, 101000)) != 3 {
			return fmt.Errorf("wrong settlement %v", data)
		}
		detail, er := e.SixCampPeakGuessCommand(rs[world], rs[accounts[1]], "playerGuessDetail", gameconfig.Row{"activityId": 815, "param": 3})
		if er != nil {
			return er
		}
		if rows := detail.(map[string]any)["playerList"].([]any); len(rows) != 1 || rows[0].(map[string]any)["serverId"] != int64(120) {
			return errors.New("fake winners")
		}
		return nil
	}); er != nil {
		t.Fatal(er)
	}
}
