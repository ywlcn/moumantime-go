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

func TestJoyLifeCivilPVPSeizeDurability(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-seize-%d", time.Now().UnixNano())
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
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": 816}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	call := func(s *storage.Store, n, op string, args gameconfig.Row) (any, []JoyLifePVPEvent, error) {
		var out any
		var events []JoyLifePVPEvent
		args["activityId"] = 816
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var er error
			out, _, _, events, er = e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[n], rs, op, args)
			return er
		})
		return out, events, er
	}
	for _, n := range names {
		if _, _, er := call(a, n, "enterPvp", gameconfig.Row{}); er != nil {
			t.Fatal(er)
		}
	}

	for _, n := range []string{names[0], names[3]} {
		if _, _, er := call(a, n, "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
			t.Fatal(er)
		}
	}
	round, _, _, _ := e.joyCivilPVPClock()
	book := func() *JoyLifePVPBook {
		w, er := a.LoadOrCreate(world, makers[world])
		if er != nil {
			t.Fatal(er)
		}
		bk, er := e.joyCivilPVPBook(w, 1)
		if er != nil {
			t.Fatal(er)
		}
		return bk
	}
	refresh := func(seconds int, indices ...int) {
		now = now.Add(time.Duration(seconds) * time.Second)
		for _, i := range indices {
			if _, _, er := call(a, names[i], "getPlaceInfo", gameconfig.Row{}); er != nil {
				t.Fatal(er)
			}
		}
	}
	refresh(20, 0, 3)
	r := book().Rounds[round]
	if r.Territories[5].Owner != 0 {
		t.Fatal("tie captured")
	}
	if _, _, er := call(a, names[1], "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
		t.Fatal(er)
	}
	refresh(20, 0, 3)
	refresh(20, 0, 3)
	r = book().Rounds[round]
	camp := r.Members[base].Camp
	enemy := r.Members[base+13].Camp
	if r.Territories[5].Progress[camp] != 30000 {
		t.Fatal("lease boundary not accounted", r.Territories[5])
	}
	refresh(0, 1)
	refresh(20, 0, 1, 3)
	r = book().Rounds[round]
	if r.Territories[5].Progress[camp] != 50000 {
		t.Fatal("resume failed", r.Territories[5])
	}
	now = now.Add(10 * time.Second)
	abort := errors.New("rollback capture")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, _, _, er := e.JoyLifeCivilPVPLifecycleCommand(rs[world], rs[names[0]], rs, "getPlaceInfo", gameconfig.Row{"activityId": 816})
		if er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if book().Rounds[round].Territories[5].Owner != 0 {
		t.Fatal("rollback capture leaked")
	}
	var wg sync.WaitGroup
	fail := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				st = b
			}
			_, _, er := call(st, names[0], "getPlaceInfo", gameconfig.Row{})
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
	r = book().Rounds[round]
	if len(r.Notices) != 3 || gameconfig.Number(r.Notices[1].Data["noticeType"]) != 4 || gameconfig.Number(r.Notices[2].Data["noticeType"]) != 4 || gameconfig.Number(r.Notices[0].Data["noticeType"]) != 6 || r.Notices[0].Data["content"] != "5" {
		t.Fatal("missing atomic capture notice", r.Notices)
	}
	if r.Territories[5].Owner != camp || r.CampScore[camp] != 200 || r.Members[base].SeizeScore != 100 || r.Members[base+4].SeizeScore != 100 {
		t.Fatal("capture score mismatch", r.Territories[5], r.CampScore)
	}
	refresh(120, 0)
	r = book().Rounds[round]
	if r.CampScore[camp] != 200 {
		t.Fatal("offline minted score")
	}
	if _, _, er := call(a, names[0], "leavePlace", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	refresh(0, 3)
	refresh(20, 3)
	refresh(20, 3)
	refresh(20, 3)
	r = book().Rounds[round]
	if list := joyPVPCampNoticeList(r, camp); len(list) != 1 || gameconfig.Number(list[0].(map[string]any)["noticeType"]) != 12 || len(joyPVPCampNoticeList(r, enemy)) != 0 {
		t.Fatal("missing or leaked lost territory notice")
	}
	if r.Territories[5].Owner != enemy || r.CampScore[enemy] != 200 {
		t.Fatal("enemy takeover failed", r.Territories[5], r.CampScore)
	}
	if _, _, er := call(a, names[0], "enterPlace", gameconfig.Row{"placeId": 5}); er != nil {
		t.Fatal(er)
	}
	if _, _, er := call(a, names[3], "leavePlace", gameconfig.Row{}); er != nil {
		t.Fatal(er)
	}
	refresh(20, 0)
	refresh(20, 0)
	refresh(20, 0)
	r = book().Rounds[round]
	if r.Territories[5].Owner != camp || r.CampScore[camp] != 200 || r.Members[base].Seizes != 2 {
		t.Fatal("repeat occupation minted", r.CampScore, r.Members[base])
	}
	c := open()
	defer c.Close()
	out, _, er := call(c, names[0], "enterPvp", gameconfig.Row{})
	if er != nil {
		t.Fatal(er)
	}
	room := out.(map[string]any)["place"].(map[string]any)
	if gameconfig.Number(room["campId"]) != camp {
		t.Fatal("reopen owner lost")
	}
	t.Log("real two-camp majority/tie/lease, rollback, 12 concurrent capture, score split, takeover, recapture cap, reopen passed")
}
