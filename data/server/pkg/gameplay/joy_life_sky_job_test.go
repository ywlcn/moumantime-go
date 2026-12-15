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

func TestJoyLifeSkyJobAllocationTransactions(t *testing.T) {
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
	a := open()
	defer a.Close()
	b := open()
	defer b.Close()
	prefix := fmt.Sprintf("joy-sky-job-%d", time.Now().UnixNano())
	world := prefix + "-world"
	base := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	names := []string{}
	for i := int64(0); i < 9; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		names = append(names, account)
		makers[account] = func() *storage.Role {
			r := &storage.Role{ID: base + i*4, Account: account, Attributes: map[string]any{"1061": int64(1), "7001": fmt.Sprintf("山峰修士%d", i)}}
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, n := range names {
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "getUserDataForEnterActivity", 817); er != nil {
				return er
			}
			if _, er := e.JoyLifeCivilizationCommand(rs[n], "startMeditate", 817); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(s *storage.Store, n, op string, args gameconfig.Row) (any, error) {
		args["activityId"] = int64(817)
		var out any
		_, er := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			var x error
			out, _, x = e.JoyLifeCivilMountCommand(rs[world], rs[n], rs, op, args)
			return x
		})
		return out, er
	}
	for _, n := range names {
		if _, err = call(a, n, "enterSectMount", gameconfig.Row{}); err != nil {
			t.Fatal(err)
		}
	}
	camp := base%4 + 301
	firstMount := 300 + (camp-301)*4 + 1
	out, err := call(a, names[0], "getMountInfo", gameconfig.Row{"campId": camp})
	if err != nil {
		t.Fatal(err)
	}
	mounts := out.(map[string]any)["mountInfoList"].([]any)
	if len(mounts) != 4 {
		t.Fatal(out)
	}
	if len(mounts[0].(map[string]any)["roomList"].([]any)) != 1 || len(mounts[1].(map[string]any)["roomList"].([]any)) != 2 || len(mounts[2].(map[string]any)["roomList"].([]any)) != 3 {
		t.Fatal(out)
	}
	major, err := call(a, names[8], "getMajorUser", gameconfig.Row{"campId": camp})
	if err != nil {
		t.Fatal(err)
	}
	if major.(map[string]any)["majorUser"].(map[string]any)["userId"] != base || major.(map[string]any)["myRank"] != int64(9) {
		t.Fatal(major)
	}
	if _, err = call(a, names[8], "enterOtherSectMount", gameconfig.Row{"mountId": firstMount, "roomId": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[8], "enterOtherSectMount", gameconfig.Row{"mountId": firstMount, "roomId": int64(999)}); !IsRefusal(err) {
		t.Fatal("nonexistent room", err)
	}
	if _, err = call(a, names[8], "leaveSectMount", gameconfig.Row{"mountId": firstMount + 3, "roomId": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if _, err = call(a, names[8], "leaveSectMount", gameconfig.Row{"mountId": firstMount + 3, "roomId": int64(1)}); !IsRefusal(err) {
		t.Fatal("duplicate leave", err)
	}
	// Transaction failure must not leak allocation, role speed, or presence changes.
	before, _ := a.LoadOrCreate(world, makers[world])
	rawBefore, _ := json.Marshal(before)
	rollback := errors.New("forced mount rollback")
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, _, er := e.JoyLifeCivilMountCommand(rs[world], rs[names[8]], rs, "enterSectMount", gameconfig.Row{"activityId": int64(817)})
		if er != nil {
			return er
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	after, _ := a.LoadOrCreate(world, makers[world])
	rawAfter, _ := json.Marshal(after)
	if string(rawBefore) != string(rawAfter) {
		t.Fatal("rollback changed world")
	}
	failures := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func(i int) {
			s := a
			if os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG") != "" && i%2 == 1 {
				s = b
			}
			_, er := call(s, names[i%9], "enterSectMount", gameconfig.Row{})
			failures <- er
		}(i)
	}
	for i := 0; i < 12; i++ {
		if er := <-failures; er != nil {
			t.Fatal(er)
		}
	}
	now = now.Add(time.Minute)
	if _, err = call(a, names[0], "getMajorUser", gameconfig.Row{"campId": camp}); err != nil {
		t.Fatal(err)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(names[0], makers[names[0]])
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.joyCivilState(r, 817, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.MountID != firstMount || p.RoomID != 1 || e.joyCivilSpeed(p) != 130 {
		t.Fatal("allocation not durable", p)
	}
	if _, err = e.JoyLifeCivilizationCommand(r, "getChangeData", 817); err != nil {
		t.Fatal(err)
	}
	p, _ = e.joyCivilState(r, 817, false)
	if p.Practice != 130 {
		t.Fatal("mount speed not applied", p.Practice)
	}
	// Real energy consumption and actual forge/equip make the last participant strongest.
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[names[8]]
		if _, er := e.JoyLifeCivilizationEnergyUse(r, 817, 30); er != nil {
			return er
		}
		v, er := e.JoyLifeCivilizationEquipmentCommand(r, "tripodDraw", 817, 0)
		if er != nil {
			return er
		}
		eq := v.(map[string]any)["equipment"].(*JoyLifeEquipment)
		_, er = e.JoyLifeCivilizationEquipmentCommand(r, "equipmentReplace", 817, eq.EquipmentID)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	out, err = call(a, names[8], "enterSectMount", gameconfig.Row{})
	if err != nil {
		t.Fatal(err)
	}
	old := out.(map[string]any)["oldMountInfo"].(map[string]any)
	latest := out.(map[string]any)["newMountInfo"].(map[string]any)
	if old["sectRank"] != int64(9) || latest["sectRank"] != int64(1) {
		t.Fatal("wrong rank change", out)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error { rs[names[8]].Set(Key(2004, 5150), false); return nil })
	if err != nil {
		t.Fatal(err)
	}
	major, err = call(a, names[0], "getMajorUser", gameconfig.Row{"campId": camp})
	if err != nil {
		t.Fatal("locked member blocked others", err)
	}
	if major.(map[string]any)["majorUser"].(map[string]any)["userId"] != base {
		t.Fatal("locked member retained leadership", major)
	}
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		other, er := e.joyCivilMountWorld(rs[world], 1)
		if er != nil {
			return er
		}
		if len(other.Members) != 0 {
			t.Fatal("274 members leaked into 263")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(7 * 24 * time.Hour)
	if _, err = call(a, names[0], "enterSectMount", gameconfig.Row{}); !IsRefusal(err) {
		t.Fatal("stale participation accepted", err)
	}
}
