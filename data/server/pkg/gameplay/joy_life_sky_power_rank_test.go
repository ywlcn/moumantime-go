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

func TestJoyLifeSkyPowerRankTransactions(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-civil-rank-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 4; i++ {
		n := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, n)
		id := base + i*4
		if i == 3 {
			id++
		}
		makers[n] = func() *storage.Role {
			r := &storage.Role{ID: id, Account: n, Attributes: map[string]any{"1061": int64(1)}}
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 817); er != nil {
				return er
			}
			if _, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, "enterSectMount", gameconfig.Row{"activityId": int64(817)}); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store) (*ActivityRankListResult, error) {
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, _, x = e.JoyLifeSkyPowerRank(rs[world], rs[names[0]], rs, 1201, 0)
			return x
		})
		if er != nil {
			return nil, er
		}
		return out.(*ActivityRankListResult), nil
	}
	initial, err := call(a)
	if err != nil {
		t.Fatal(err)
	}
	var rows struct {
		RankTemp []JoyLifePowerRow `json:"rankTemp"`
		RankInfo []JoyLifePowerRow `json:"rankInfo"`
	}
	if err = json.Unmarshal([]byte(initial.RankMsg.RankList), &rows); err != nil || len(rows.RankTemp) != 4 || len(rows.RankInfo) != 4 || rows.RankTemp[0].PlayerID != base || rows.RankTemp[0].Param == "" {
		t.Fatal("real faction rank", initial, err)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		v, _, er := e.JoyLifeSkyFactionRank(rs[world], rs[names[0]], rs, 1203, 0)
		if er != nil {
			return er
		}
		if er = json.Unmarshal([]byte(v.(*ActivityRankListResult).RankMsg.RankList), &rows); er != nil {
			return er
		}
		if len(rows.RankTemp) != 3 {
			t.Fatal("faction leaked other camp", rows)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			v, er := call(s)
			if er == nil && v.RankMsg.RankList != initial.RankMsg.RankList {
				er = errors.New("rank drift")
			}
			ch <- er
		}(i)
	}
	for i := 0; i < 12; i++ {
		if er := <-ch; er != nil {
			t.Fatal(er)
		}
	}
	// Real equipment changes force a new allocation and higher rank, atomically.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[2]]
		if _, er := e.JoyLifeCivilizationEnergyUse(r, 817, 30); er != nil {
			return er
		}
		v, er := e.JoyLifeCivilizationEquipmentCommand(r, "tripodDraw", 817, 0)
		if er != nil {
			return er
		}
		_, er = e.JoyLifeCivilizationEquipmentCommand(r, "equipmentReplace", 817, v.(map[string]any)["equipment"].(*JoyLifeEquipment).EquipmentID)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	before, _ := a.LoadOrCreate(world, makers[world])
	raw, _ := json.Marshal(before)
	abort := errors.New("rank allocation rollback")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if _, _, er := e.JoyLifeSkyPowerRank(rs[world], rs[names[0]], rs, 1201, 0); er != nil {
			return er
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	after, _ := a.LoadOrCreate(world, makers[world])
	raw2, _ := json.Marshal(after)
	if string(raw) != string(raw2) {
		t.Fatal("allocation rollback leaked")
	}
	updated, err := call(a)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(updated.RankMsg.RankList), &rows); err != nil || rows.RankTemp[0].PlayerID != base+8 || updated.RankMsg.MyRank != 2 {
		t.Fatal("equipment did not reorder actual rank", updated, err)
	}
	c := open()
	defer c.Close()
	reopened, err := call(c)
	if err != nil || reopened.RankMsg.RankList != updated.RankMsg.RankList {
		t.Fatal("rank reopen", err)
	}
	for _, v := range [][2]int64{{1204, 0}, {1201, 1}} {
		_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			_, _, er := e.JoyLifeSkyPowerRank(rs[world], rs[names[0]], rs, v[0], v[1])
			return er
		})
		if !IsRefusal(err) {
			t.Fatal("invalid rank accepted", err)
		}
	}
	_, end, _ := e.activityPeriod()
	now = time.Unix(end+1, 0)
	settled, er := call(c)
	if er != nil || settled.RankMsg.RankList != updated.RankMsg.RankList {
		t.Fatal("display rank drift", er)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(a); !IsRefusal(err) {
		t.Fatal("old participation accepted", err)
	}
}
