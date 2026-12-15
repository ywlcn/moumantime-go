package gameplay

import (
	"errors"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sync"
	"testing"
	"time"
)

func TestJoyLifePublicWindow(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	r := &storage.Role{ID: 1, Account: "public-window", Attributes: map[string]any{"1061": int64(1)}}
	if e.JoyLifePublished(r) {
		t.Fatal("locked publication")
	}
	r.Set(Key(2004, 5150), true)
	if !e.JoyLifePublished(r) {
		t.Fatal("unlocked publication")
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end, 0)
	detail, err := e.JoyLifeDetail(r)
	if err != nil {
		t.Fatal(err)
	}
	params := detail.(map[string]any)["detailConfig"].(map[string]any)["commonConfig"].(map[string]any)["paramConfig"].([]any)
	closed := false
	for _, v := range params {
		row := v.(map[string]any)
		if row["param"] == "XIUXIAN_PVP_IS_OPEN" {
			closed = row["value"] == "0"
		}
	}
	if !closed {
		t.Fatal("display day pvp still open")
	}
	w := &storage.Role{ID: 2, Account: "world", Attributes: map[string]any{}}
	if _, _, _, err = e.JoyLifePVPEntryCommand(w, r, map[string]*storage.Role{r.Account: r}, "enterPvp", gameconfig.Row{"activityId": 814}); !IsRefusal(err) {
		t.Fatal("display day entry", err)
	}
	if _, err = e.JoyLifeFactionRank(w, r, nil, 1204, 0); !IsRefusal(err) {
		t.Fatal("unknown rank", err)
	}
	if _, err = e.JoyLifeFactionRank(w, r, nil, 1203, 1); !IsRefusal(err) {
		t.Fatal("unknown partition", err)
	}
	r.Set(1061, 0)
	if e.JoyLifePublished(r) {
		t.Fatal("invalid server publication")
	}
}

func TestJoyLifePublicDurability(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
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
	a, b := open(), open()
	defer a.Close()
	defer b.Close()
	prefix := fmt.Sprintf("joy-pvp-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + 4*i
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1), "7001": "治理修士"}}
			r.Set(Key(2004, 5150), true)
			r.Set(Key(2004, 116), true)
			r.Set(5015, 1)
			r.Set(Key(13005, 101000), 10000)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifePracticeCommand(rs[n], "getUserDataForEnterActivity", 814); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, n, op string) (any, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, er = e.JoyLifePVPEntryCommand(rs[world], rs[n], rs, op, gameconfig.Row{"activityId": 814})
			return er
		})
		return out, er
	}
	if _, err = call(a, names[0], "getPlaceInfo"); !IsRefusal(err) {
		t.Fatal("map before entry", err)
	}
	info, err := call(a, names[0], "getPvpInfo")
	if err != nil {
		t.Fatal(err)
	}
	clock := info.(map[string]any)
	if clock["status"] != int64(2) || gameconfig.Number(clock["endTime"])-gameconfig.Number(clock["startTime"]) != 86100000 {
		t.Fatal(clock)
	}
	rollback := errors.New("rollback pvp join")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, er := e.JoyLifePVPEntryCommand(rs[world], rs[names[0]], rs, "enterPvp", gameconfig.Row{"activityId": 814})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	w, err := a.LoadOrCreate(world, makers[world])
	if err != nil {
		t.Fatal(err)
	}
	book, err := e.joyPVPBook(w, 1)
	mounts, mountErr := e.joyMountWorld(w, 1)
	if mountErr != nil || len(mounts.Members) != 0 {
		t.Fatal("enrollment rollback leaked", mountErr)
	}
	if err != nil || len(book.Rounds) != 0 {
		t.Fatal("rollback leaked", book, err)
	}
	var wg sync.WaitGroup
	fail := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := call(s, names[i%len(names)], "enterPvp")
			fail <- er
		}(i)
	}
	wg.Wait()
	close(fail)
	for er := range fail {
		if er != nil {
			t.Fatal(er)
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, er := e.joyPVPBook(rs[world], 1)
		if er != nil {
			return er
		}
		round, _, _, _ := e.joyPVPClock()
		if len(v.Rounds[round].Members) != 4 {
			return fmt.Errorf("duplicate members: %d", len(v.Rounds[round].Members))
		}
		m := v.Rounds[round].Members[base]
		m.Property["hp"] = int64(1)
		return writePrivate(rs[world], joyPVPKey(1), v)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[0], "leavePvp"); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[0], "leavePvp"); !IsRefusal(err) {
		t.Fatal("double leave", err)
	}
	c := open()
	defer c.Close()
	out, err := call(c, names[0], "enterPvp")
	if err != nil {
		t.Fatal(err)
	}
	u := out.(map[string]any)["pvpUserData"].(map[string]any)
	if gameconfig.Number(u["property"].(map[string]any)["hp"]) != 1 {
		t.Fatal("reenter healed", u)
	}
	mapView, err := call(c, names[0], "getPlaceInfo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mapView.(map[string]any)["placeList"].([]any)) != 18 {
		t.Fatal(mapView)
	}
	now = now.Add(24 * time.Hour)
	if _, err = call(c, names[0], "getPlaceInfo"); !IsRefusal(err) {
		t.Fatal("previous round presence", err)
	}
	out, err = call(c, names[0], "enterPvp")
	if err != nil {
		t.Fatal(err)
	}
	if gameconfig.Number(out.(map[string]any)["pvpUserData"].(map[string]any)["property"].(map[string]any)["hp"]) <= 1 {
		t.Fatal("new round snapshot", out)
	}
	_, day, _, _ := e.joyPVPClock()
	now = time.Unix(day+100, 0)
	if _, err = call(c, names[0], "enterPvp"); err != nil {
		t.Fatal("prepare entry", err)
	}
	_, err = c.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, op := range []string{"enterPlace", "leavePlace", "move", "attack"} {
			_, _, _, _, er := e.JoyLifePVPLifecycleCommand(rs[world], rs[names[0]], rs, op, gameconfig.Row{"activityId": 814, "placeId": 1, "attackUserId": base + 1})
			if !IsRefusal(er) {
				return fmt.Errorf("prepare mutation %s allowed: %v", op, er)
			}
		}
		ranking, er := e.JoyLifeFactionRank(rs[world], rs[names[0]], []*storage.Role{rs[names[1]], rs[names[2]], rs[names[3]]}, 1203, 0)
		if er != nil {
			return er
		}
		if ranking.RankMsg.MyRank < 1 || ranking.RankMsg.MyRank > 3 {
			return fmt.Errorf("invalid actual faction rank: %+v", ranking)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	if _, err = call(c, names[0], "enterPvp"); !IsRefusal(err) {
		t.Fatal("old week entry", err)
	}
}
