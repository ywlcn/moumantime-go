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

func TestSkyBattlePromotionAckRequiresReceipt(t *testing.T) {
	e := teamPveTestEngine(t)
	p, _, _ := e.activityPeriod()
	e.Now = func() time.Time { return time.Unix(p+4*86400+100, 0) }
	r := teamPveTestRole(t, e, 12345, "sky-ack")
	r.Set(Key(2004, 8029), 1)
	r.Set(1061, 1)
	world := &storage.Role{ID: 9000001, Account: "sky-empty", Attributes: map[string]any{}}
	entered, _, err := e.SkyBattleTeamCommand(world, r, "enter", gameconfig.Row{"activityId": 805})
	if err != nil || entered.(map[string]any)["battleRoomId"] != int64(0) {
		t.Fatal("no history entry", entered, err)
	}
	if !IsRefusal(e.SkyBattleDisplayAck(r, Key(9329, 805), 3)) {
		t.Fatal("unsettled promotion acknowledged")
	}
	if err := writePrivate(r, skyBattleScoreReceiptKey, &SkyBattleScoreReceipt{Period: p}); err != nil {
		t.Fatal(err)
	}
	if err := e.SkyBattleDisplayAck(r, Key(9329, 805), 3); err != nil {
		t.Fatal("actual points receipt rejected in final stage", err)
	}
	e.Now = func() time.Time { return time.Unix(p+7*86400+100, 0) }
	if !IsRefusal(e.SkyBattleDisplayAck(r, Key(9329, 805), 3)) {
		t.Fatal("stale promotion acknowledged")
	}
}

func TestSkyBattlePublicWindowAndDurableDisplay(t *testing.T) {
	e := teamPveTestEngine(t)
	start, _, _ := e.activityPeriod()
	now := time.Unix(start, 0)
	e.Now = func() time.Time { return now }
	r := teamPveTestRole(t, e, 123456, "public")
	r.Set(Key(2004, 8029), 1)
	r.Set(1061, 1)
	for _, offset := range []int64{0, 86400, 2 * 86400, 4*86400 - 1, 4 * 86400, 6 * 86400} {
		now = time.Unix(start+offset, 0)
		want := offset < 7*86400
		if e.SkyBattlePublished(r) != want {
			t.Fatal("publication", offset)
		}
		detail, err := e.GenericActivityDetail(r, 805)
		if (err == nil) != want {
			t.Fatal("detail", offset, err)
		}
		if want {
			d := detail.(map[string]any)
			c := d["detailConfig"].(map[string]any)
			u := map[string]any{}
			if json.Unmarshal([]byte(c["uniqueConfig"].(string)), &u) != nil || len(u) != 4 {
				t.Fatal("config", u)
			}
			stage := e.skyBattlePublicStage()
			if stage["endMs"].(int64) <= e.Now().UnixMilli() {
				t.Fatal("expired stage", stage)
			}
			if (stage["timeType"] == int64(2)) != (offset >= 2*86400 && offset < 4*86400 || offset >= 4*86400+3600 && offset < 5*86400) {
				t.Fatal(stage)
			}
		}
	}
	now = time.Unix(start+2*86400+100, 0)
	r.Set(Key(2004, 8029), 0)
	if e.SkyBattlePublished(r) {
		t.Fatal("locked published")
	}
	r.Set(Key(2004, 8029), 1)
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
	s := open()
	defer s.Close()
	account := fmt.Sprintf("sky-public-%d", time.Now().UnixNano())
	r.Account = account
	r.ID = time.Now().UnixNano() % 1000000000000
	makeRole := func() *storage.Role { return r }
	makers := map[string]func() *storage.Role{account: makeRole}
	if _, err := s.TransactionMany(makers, func(map[string]*storage.Role) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.TransactionMany(makers, func(rs map[string]*storage.Role) error { return e.SkyBattleDisplayAck(rs[account], Key(4329, 805), 1) }); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	stop := errors.New("rollback")
	if _, err := s.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if err := e.SkyBattleDisplayAck(rs[account], 10329, 1); err != nil {
			return err
		}
		return stop
	}); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	if _, err := reopened.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		p := rs[account]
		if Get(p, Key(4329, 805)) != 1 || Get(p, 10329) != 0 {
			t.Fatal("persistence or rollback", p.Attributes)
		}
		for _, v := range [][2]int64{{Key(4329, 806), 1}, {Key(4329, 805), 0}, {10329, 2}, {5329, 1}, {Key(9329, 805), 4}, {2329, 1}, {6329, 1}} {
			if !IsRefusal(e.SkyBattleDisplayAck(p, v[0], v[1])) {
				t.Fatal("accepted forged", v)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(start+4*86400+3700, 0)
	if out := os.Getenv("SKY_PUBLIC_CONFIG_OUT"); out != "" {
		d, err := e.SkyBattleDetail(r)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{"detail": d, "stage": e.skyBattlePublicStage(), "now": e.Sec()})
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
