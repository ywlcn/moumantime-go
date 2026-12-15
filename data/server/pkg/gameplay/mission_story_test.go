package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestMissionStoryThrough306AndUpgradeReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if path := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); path != "" {
			return storage.OpenConfig(path)
		}
		return storage.New(dir)
	}
	account := fmt.Sprintf("story-test-%d", time.Now().UnixNano())
	id := time.Now().UnixNano()%1000000000000 + 1000000
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	init := func() *storage.Role { return &storage.Role{ID: id, Account: account, Attributes: map[string]any{}} }
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		for k, v := range map[int64]int64{5001: 7, 1007: 2, 1030: 206, 10200101022: 1, 10200102022: 1, 101024: 102001, 1002004: 1, 101021: 30, 102021: 101, 10000113005: 1000000, 10000213005: 1000000, 10001113005: 5000} {
			r.Set(k, v)
		}
		if err := e.Sync(r); err != nil {
			return err
		}
		if Get(r, 50302004) != 0 {
			t.Fatal("upgrade unlocked too early")
		}
		for _, mission := range []int64{206, 306} {
			if mission == 306 {
				for id := int64(301); id <= 305; id++ {
					if _, err := e.MissionNormal(r, id, true); err != nil {
						return err
					}
				}
			}
			out, err := e.MissionBoss(r)
			if err != nil {
				return err
			}
			result := out.(map[string]any)["result"].(battle.Result)
			if !result.Win || result.Round != 1 {
				t.Fatal("authored tutorial failed")
			}
			var report struct {
				Fighters []struct {
					Giants []struct {
						ID int64 `json:"giantTid"`
					} `json:"giants"`
				} `json:"fighterList"`
			}
			if err := json.Unmarshal([]byte(result.Report), &report); err != nil {
				return err
			}
			if len(report.Fighters) != 2 || len(report.Fighters[0].Giants) != 2 || report.Fighters[0].Giants[1].ID != 102010 {
				t.Fatal("missing guest")
			}
			if _, err := e.MissionBoss(r); !IsRefusal(err) {
				t.Fatal("replayed boss", err)
			}
			if err := e.Sync(r); err != nil {
				return err
			}
		}
		if Get(r, 1030) != 401 || Get(r, 50302004) == 0 {
			t.Fatal("306 progression or level unlock missing")
		}
		before := Get(r, 10001113005)
		if err := e.GiantLevel(r, 102001, 1); err != nil {
			return err
		}
		if Get(r, 10200102022) != 2 || Get(r, 10001113005) >= before {
			t.Fatal("upgrade cost/state not applied")
		}
		if Get(r, 10201001022) != 0 || Get(r, 201024) != 0 || Get(r, 11201013005) != 0 {
			t.Fatal("temporary guest became owned")
		}
		if _, err := e.missionStoryResult(r, 406); !IsRefusal(err) {
			t.Fatal("tutorial applied outside scope")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.LoadOrCreate(account, init)
	if err != nil {
		t.Fatal(err)
	}
	if Get(r, 1030) != 401 || Get(r, 10200102022) != 2 || Get(r, 10201001022) != 0 {
		t.Fatal("reopen lost progress")
	}
}

func TestXuanyuanPermanentUnlockRequiresFragments(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(13005, 112010), 49)
	if err = e.GiantUnlock(r, 102010); !IsRefusal(err) {
		t.Fatal("unearned permanent giant", err)
	}
	if Get(r, Key(1022, 102010)) != 0 || Get(r, Key(13005, 112010)) != 49 {
		t.Fatal("failed unlock mutated assets")
	}
	r.Set(Key(13005, 112010), 50)
	if err = e.GiantUnlock(r, 102010); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1022, 102010)) != 1 || Get(r, Key(13005, 112010)) != 0 {
		t.Fatal("permanent unlock missing or fragments not spent")
	}
	if err = e.GiantUnlock(r, 102010); err != nil {
		t.Fatal("owned giant replay failed", err)
	}
	if Get(r, Key(1022, 102010)) != 1 || Get(r, Key(13005, 112010)) != 0 {
		t.Fatal("repeated unlock changed assets")
	}
}
