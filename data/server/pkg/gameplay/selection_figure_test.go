package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
)

func TestStrategyFigureBookAndPetBoxes(t *testing.T) {
	e := buildRemainingEngine(t)
	r := &storage.Role{Attributes: map[string]any{}}
	r.Set(Key(2004, 125), 1)

	uid, err := e.DeliverMail(r, "boxes", 998, "[]", &Award{IDs: []int64{110301, 117001, 117014, 148002, 110172, 110339, 110152}, Counts: []int64{1, 1, 1, 1, 1, 1, 1}})
	if err != nil || uid == 0 {
		t.Fatal(err, uid)
	}
	if _, err = e.MailAction(r, "getReward", uid); err != nil {
		t.Fatal(err)
	}
	if Get(r, Key(13005, 110301)) != 1 || Get(r, Key(13005, 117001)) != 1 || Get(r, Key(13005, 148002)) != 1 || Get(r, Key(13005, 110172)) != 1 || Get(r, Key(13005, 110339)) != 1 || Get(r, Key(13005, 110152)) != 1 {
		t.Fatal("selection or figure mail did not enter the bag", Get(r, Key(13005, 110301)), Get(r, Key(13005, 117001)), Get(r, Key(13005, 148002)))
	}
	if Get(r, Key(13005, 117014)) != 0 || Get(r, Key(20003, 1009)) < e.Sec()+2592000 {
		t.Fatal("timed figure was not applied", Get(r, Key(13005, 117014)), Get(r, Key(20003, 1009)), e.Sec())
	}
	if err = e.UseFigure(r, 1009); err != nil {
		t.Fatal(err)
	}
	if err = e.UpgradeFigure(r, 117001); err != nil || Get(r, Key(34003, 117001)) != 1 {
		t.Fatal("permanent figure token", err)
	}
	if err = e.UseFigure(r, 11); err != nil || Get(r, 3003) != 11 {
		t.Fatal("figure still locked", err, Get(r, 3003))
	}

	if _, err = e.UseItem(r, 110301, 1, []int64{0}, []int64{1}); err != nil {
		t.Fatal(err)
	}
	ploy := e.Config.Get("AwardItem", gameconfig.Number(e.Config.Get("AwardPack", 243178).A("list")[0])).N("item")
	owned, err := e.PloySnapshot(r)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range owned {
		if row.Tid == ploy {
			found = true
		}
	}
	if !found || Get(r, Key(13005, 110301)) != 0 {
		t.Fatal("strategy box did not grant", ploy, owned)
	}

	if _, err = e.UseItem(r, 110172, 1, []int64{0}, []int64{1}); err != nil || Get(r, Key(13005, 117001)) != 1 {
		t.Fatal("figure box", err, Get(r, Key(13005, 117001)))
	}
	book := e.Config.Get("AwardItem", gameconfig.Number(e.Config.Get("AwardPack", 244008).A("list")[0])).N("item")
	before := Get(r, Key(13005, book))
	if _, err = e.UseItem(r, 110339, 1, []int64{0}, []int64{1}); err != nil || Get(r, Key(13005, book)) != before+1 {
		t.Fatal("book box", err, book, Get(r, Key(13005, book)))
	}
	pet := e.Config.Get("AwardItem", gameconfig.Number(e.Config.Get("AwardPack", 243107).A("list")[0])).N("item")
	if _, err = e.UseItem(r, 110152, 1, []int64{0}, []int64{1}); err != nil || Get(r, Key(1071, pet)) == 0 {
		t.Fatal("pet box", err, pet)
	}
}

func TestWorkCardCoversHugeProduction(t *testing.T) {
	e := buildRemainingEngine(t)
	r := buildRemainingRole()
	r.Set(Key(2020, 301), 4)
	r.Set(Key(13005, 100001), 0)
	r.Set(Key(3020, 402), 1)
	r.Set(Key(2020, 402), 1)
	r.Set(Key(4020, 402), 500000000000)
	r.Set(Key(13005, 110178), 5)
	cost, err := e.BuildOneKey(r, 301, 1, 2, false)
	if err != nil || Get(r, Key(2020, 301)) != 5 || cost["110178"] < 1 || cost["110178"] > 5 {
		t.Fatal(err, cost, Get(r, Key(2020, 301)))
	}
}
