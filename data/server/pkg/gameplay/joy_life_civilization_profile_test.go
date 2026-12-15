package gameplay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestJoyLifeCivilProfileActualEquipmentAndReadIsolation(t *testing.T) {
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
	prefix := fmt.Sprintf("joy-civil-profile-%d", time.Now().UnixNano())
	id := time.Now().UnixMilli() * 100
	makers := map[string]func() *storage.Role{}
	for i := int64(0); i < 3; i++ {
		account := fmt.Sprintf("%s-%d", prefix, i)
		makers[account] = func() *storage.Role {
			r := &storage.Role{ID: id + i, Account: account, Attributes: map[string]any{"7001": fmt.Sprintf("独立修炼者%d", i), "1061": int64(1)}}
			r.Set(Key(2004, 5150), true)
			return r
		}
	}
	viewer, owner, absent := prefix+"-0", prefix+"-1", prefix+"-2"
	_, err = a.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, account := range []string{viewer, owner} {
			if _, er := e.JoyLifeCivilizationCommand(rs[account], "getUserDataForEnterActivity", 816); er != nil {
				return er
			}
		}
		if _, er := e.JoyLifeCivilizationEnergyUse(rs[owner], 816, 30); er != nil {
			return er
		}
		out, er := e.JoyLifeCivilizationEquipmentCommand(rs[owner], "tripodDraw", 816, 0)
		if er != nil {
			return er
		}
		equipment := out.(map[string]any)["equipment"].(*JoyLifeEquipment)
		_, er = e.JoyLifeCivilizationEquipmentCommand(rs[owner], "equipmentReplace", 816, equipment.EquipmentID)
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	rs, err := a.RolesByID([]int64{id, id + 1, id + 2})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(rs[id+1])
	out, err := e.JoyLifeCivilizationOtherUserInfo(rs[id], rs[id+1], 816)
	if err != nil {
		t.Fatal(err)
	}
	info := out.(map[string]any)["otherUserInfo"].(map[string]any)
	member := info["userMountInfo"].(map[string]any)
	if member["userId"] != id+1 || member["name"] != "独立修炼者1" || member["sectId"].(int64) < 101 || member["sectId"].(int64) > 104 || len(info["equipList"].([]any)) != 1 {
		t.Fatal(info)
	}
	p, err := e.joyCivilState(rs[id+1], 816, false)
	if err != nil {
		t.Fatal(err)
	}
	_, power := e.joyCivilProperty(p)
	if info["powerVal"] != power {
		t.Fatal("invented power")
	}
	after, _ := json.Marshal(rs[id+1])
	if !bytes.Equal(before, after) {
		t.Fatal("public view mutated target")
	}
	if _, err = e.JoyLifeCivilizationOtherUserInfo(rs[id], rs[id+2], 816); !IsRefusal(err) {
		t.Fatal("created absent participation", err)
	}
	_ = absent
	b := open()
	defer b.Close()
	failures := make(chan error, 12)
	for i := 0; i < 12; i++ {
		go func() {
			rows, er := b.RolesByID([]int64{id, id + 1})
			if er == nil {
				_, er = e.JoyLifeCivilizationOtherUserInfo(rows[id], rows[id+1], 816)
			}
			failures <- er
		}()
	}
	for i := 0; i < 12; i++ {
		if er := <-failures; er != nil {
			t.Fatal(er)
		}
	}
	rs[id].Set(Key(2004, 5150), false)
	if _, err = e.JoyLifeCivilizationOtherUserInfo(rs[id], rs[id+1], 816); !IsRefusal(err) {
		t.Fatal("locked viewer accepted", err)
	}
	rs[id].Set(Key(2004, 5150), true)
	now = now.Add(7 * 24 * time.Hour)
	if _, err = e.JoyLifeCivilizationOtherUserInfo(rs[id], rs[id+1], 816); !IsRefusal(err) {
		t.Fatal("stale participant accepted", err)
	}
	c := open()
	defer c.Close()
	r, err := c.LoadOrCreate(owner, makers[owner])
	if err != nil {
		t.Fatal(err)
	}
	final, _ := json.Marshal(r)
	if !bytes.Equal(before, final) {
		t.Fatal("public reads altered saved role")
	}
}
