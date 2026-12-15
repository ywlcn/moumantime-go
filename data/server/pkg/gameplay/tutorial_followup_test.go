package gameplay

import (
	"fmt"
	"os"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestTutorialRiverAndSoldierReload(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	dir := t.TempDir()
	open := func() (*storage.Store, error) {
		if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
			return storage.OpenConfig(p)
		}
		return storage.New(dir)
	}
	s, err := open()
	if err != nil {
		t.Fatal(err)
	}
	account := fmt.Sprintf("tutorial-followup-%d", time.Now().UnixNano())
	init := func() *storage.Role {
		return &storage.Role{ID: time.Now().UnixNano()%1000000000000 + 1000000, Account: account, Attributes: map[string]any{}}
	}
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		r.Set(5001, 11)
		r.Set(1007, 2)
		if er := e.reconcileRiverGiant(r); er != nil {
			return er
		}
		if Get(r, Key(1022, 102003)) != 0 {
			t.Fatal("premature giant")
		}
		// Chapter 4 unlocks the three configured flood-material events.
		r.Set(31010, 4)
		for i, id := range []int64{104, 105, 106} {
			if er := e.Trigger(r, int64(11+i)); er != nil {
				return er
			}
			if er := e.MapState(r, id, 4); er != nil {
				return er
			}
			if _, er := e.MapAward(r, id); er != nil {
				return er
			}
			if _, er := e.MapAward(r, id); er != nil {
				return er
			}
		}
		for item, want := range map[int64]int64{100027: 1000, 100028: 1000, 100026: 300} {
			if Get(r, Key(13005, item)) != want {
				t.Fatalf("material %d wrong or duplicated", item)
			}
		}
		if _, er := e.FinishTimeTask(r, 2); er != nil {
			return er
		}
		if er := e.Guide(r, 2024); er != nil {
			return er
		}
		if er := e.MapState(r, 100, 2); er != nil {
			return er
		}
		if er := e.Guide(r, 2020); er == nil {
			t.Fatal("river story before minigame")
		}
		// RiverGame reports this flag through role.updateDt; this test isolates
		// the gameplay/persistence chain, not the browser minigame controls.
		r.Set(2014, true)
		if er := e.reconcileRiverGiant(r); er != nil {
			return er
		}
		if Get(r, Key(1022, 102003)) != 0 {
			t.Fatal("giant before joining story")
		}
		if er := e.Guide(r, 2020); er != nil {
			return er
		}
		if er := e.Sync(r); er != nil {
			return er
		}
		if Get(r, Key(1022, 102003)) != 1 {
			t.Fatal("Da Yu missing")
		}
		if er := e.SetCombatTeam(r, []int64{3}, []int64{102003}); er != nil {
			return er
		}
		// Exact screenshot setup: 250 troops including 167 wounded.
		for key, value := range map[int64]int64{102021: 101, 101021: 250, 114021: 167, 20901012: 1, 20102020: 4} {
			r.Set(key, value)
		}
		for _, item := range []int64{100001, 100002, 100003} {
			r.Set(Key(13005, item), 100000)
		}
		if er := e.UpgradeSoldier(r, 101); er != nil {
			return er
		}
		if Get(r, Key(2021, 1)) != 102 || Get(r, Key(4021, 1)) != 2 || Get(r, Key(14021, 1)) != 167 {
			t.Fatal("wounded camp did not keep its soldiers", Get(r, Key(2021, 1)), Get(r, Key(4021, 1)), Get(r, Key(14021, 1)))
		}
		if Get(r, Key(13005, 100003)) != 92500 || Get(r, Key(13005, 100002)) != 60000 {
			t.Fatal("upgrade cost mismatch", Get(r, Key(13005, 100003)), Get(r, Key(13005, 100002)))
		}
		if er := e.UpgradeSoldier(r, 101); er == nil {
			t.Fatal("duplicate upgrade accepted")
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
	_, err = s.Transaction(account, init, func(r *storage.Role) error {
		if er := e.Sync(r); er != nil {
			return er
		}
		if Get(r, 3024) != 0 {
			t.Fatal("unexpected unkeyed formation")
		}
		if Get(r, 301024) != 102003 || Get(r, 102021) != 102 || Get(r, 114021) != 167 || Get(r, Key(4021, 1)) != 2 || Get(r, Key(13005, 112003)) != 0 {
			t.Fatal("reload lost state or duplicated giant", Get(r, 102021), Get(r, 114021), Get(r, Key(4021, 1)))
		}
		delete(r.State, "river-giant:v1")
		r.Set(Key(2022, 102003), 9)
		if er := e.reconcileRiverGiant(r); er != nil {
			return er
		}
		if Get(r, Key(2022, 102003)) != 9 || Get(r, Key(13005, 112003)) != 0 {
			t.Fatal("existing giant changed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEarlyStoryConditionCoverage(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{Attributes: map[string]any{}}
	for _, row := range cfg.Tables["ComTask"] {
		if row.N("lib") < 1001 || row.N("lib") > 1006 {
			continue
		}
		_, err := e.Check(r, row["need_con"], 0)
		if err != nil {
			t.Errorf("task %d condition: %v", row.N("tid"), err)
		}
		for _, pair := range row.A("award") {
			a := pair.([]any)
			if cfg.Get("Item", gameconfig.Number(a[0])) == nil {
				t.Errorf("task %d missing reward config", row.N("tid"))
			}
		}
	}
}

func TestMailMateClaimAndPartialHeal(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "mate-mail", Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)
	uid, err := e.DeliverMail(r, "mate-mail-1", 998, "[]", &Award{IDs: []int64{103001}, Counts: []int64{2}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	init := cfg.Get("Mate", 103001).N("init_charm")
	charm := cfg.Constants.N("TOUR_MATE_ADD_CHARM")
	if Get(r, Key(1023, 103001)) == 0 || Get(r, Key(2023, 103001)) != init+charm {
		t.Fatal("mate mail did not unlock", Get(r, Key(1023, 103001)), Get(r, Key(2023, 103001)))
	}
	uid, err = e.DeliverMail(r, "mate-mail-2", 998, "[]", &Award{IDs: []int64{103001}, Counts: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(2023, 103001)) != init+charm*2 {
		t.Fatal("duplicate mate mail", Get(r, Key(2023, 103001)))
	}
	s := cfg.Get("Soldier", 101)
	r.Set(Key(2021, 1), 101)
	r.Set(Key(14021, 1), 10)
	rate := s.N("heal_rate")
	// Pay for exactly three soldiers and no more.
	for i, raw := range s.A("cost_item") {
		unit := int64(float64(gameconfig.Number(s.A("cost_count")[i])) * float64(rate) / 1000)
		if unit < 1 {
			unit = 1
		}
		r.Set(Key(13005, gameconfig.Number(raw)), unit*3)
	}
	if n := e.healableCount(r, 1, 10); n != 3 {
		t.Fatal("partial heal count", n)
	}
	if err = e.healAffordable(r); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(14021, 1)) != 7 {
		t.Fatal("wounded left", Get(r, Key(14021, 1)))
	}
}

func TestMailCarClaim(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "car-mail", Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)
	uid, err := e.DeliverMail(r, "car-mail-1", 998, "[]", &Award{IDs: []int64{116007}, Counts: []int64{2}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1098, 6)) != 1 || Get(r, Key(5098, 6)) != 1 || Get(r, 2098) != 6 || Get(r, Key(13005, 116007)) != 1 || Get(r, Key(2004, 164)) == 0 {
		t.Fatal("car voucher did not unlock", Get(r, Key(1098, 6)), Get(r, 2098), Get(r, Key(13005, 116007)))
	}
	uid, err = e.DeliverMail(r, "car-mail-2", 998, "[]", &Award{IDs: []int64{116007}, Counts: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 116007)) != 2 {
		t.Fatal("duplicate car voucher", Get(r, Key(13005, 116007)))
	}
	uid, err = e.DeliverMail(r, "car-mail-3", 998, "[]", &Award{IDs: []int64{116004}, Counts: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(1098, 3)) != 1 || Get(r, Key(13005, 116004)) != 1 {
		t.Fatal("named car mail", Get(r, Key(1098, 3)), Get(r, Key(13005, 116004)))
	}
	uid, err = e.DeliverMail(r, "car-mail-4", 998, "[]", &Award{IDs: []int64{116003}, Counts: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 116003)) != 1 {
		t.Fatal("unlinked car item", Get(r, Key(13005, 116003)))
	}
}

func TestMailSelectionBoxAndLargeCampaignBox(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Config: cfg}
	r := &storage.Role{ID: 1, Account: "box-mail", Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)
	uid, err := e.DeliverMail(r, "mate-box", 998, "[]", &Award{IDs: []int64{141001}, Counts: []int64{1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 141001)) != 1 {
		t.Fatal("mate box was not claimed", Get(r, Key(13005, 141001)))
	}
	// Bag ItemSelect uses item.useItem with pack indexes, not oneKeyUse.
	if _, err = e.UseItem(r, 141001, 1, []int64{0}, []int64{1}); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 141001)) != 0 || Get(r, Key(1023, 103012)) != 1 {
		t.Fatal("mate box use", Get(r, Key(13005, 141001)), Get(r, Key(1023, 103012)))
	}
	r.Set(1007, 13)
	r.Set(Key(13005, 110118), 20)
	if _, err = e.OpenBox(r, 110118, 20); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110118)) != 0 {
		t.Fatal("campaign boxes were not spent")
	}
}
