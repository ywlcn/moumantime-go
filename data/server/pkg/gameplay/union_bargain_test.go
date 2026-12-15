package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestUnionBargainOffersOnceAndExpiry(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	for day := 0; day < 3; day++ {
		g := &UnionData{Members: map[int64]UnionMember{1: {ID: 1}, 2: {ID: 2}}, BuildValue: 9}
		e.startUnionBargain(g)
		if g.Bargain != nil {
			t.Fatal("offer before construction threshold")
		}
		g.BuildValue = 10
		e.startUnionBargain(g)
		if g.Bargain == nil {
			t.Fatal("offer not started")
		}
		r := &storage.Role{ID: 1, Attributes: map[string]any{}}
		peer := &storage.Role{ID: 2, Attributes: map[string]any{}}
		if _, err = e.unionBargainCommand(g, &storage.Role{ID: 3}, "bargain"); err == nil {
			t.Fatal("new member bypassed snapshot")
		}
		if _, err = e.unionBargainCommand(g, r, "bargain"); err != nil {
			t.Fatal(err)
		}
		if g.Bargain.Price != 944 {
			t.Fatal("unexpected split price")
		}
		if _, err = e.unionBargainCommand(g, r, "bargain"); err == nil {
			t.Fatal("duplicate cut")
		}
		if _, err = e.unionBargainCommand(g, r, "bargainBuy"); err == nil {
			t.Fatal("purchase without currency")
		}
		if _, err = e.unionBargainCommand(g, peer, "bargain"); err != nil {
			t.Fatal(err)
		}
		if g.Bargain.Price != 0 {
			t.Fatal("fully cut price")
		}
		if _, err = e.unionBargainCommand(g, r, "bargainBuy"); err != nil {
			t.Fatal(err)
		}
		row := cfg.Get("Bargain", g.Bargain.Tid)
		for i, id := range row.A("item") {
			if Get(r, Key(13005, gameconfig.Number(id))) != gameconfig.Number(row.A("count")[i]) {
				t.Fatal("original reward not delivered")
			}
		}
		if _, err = e.unionBargainCommand(g, r, "bargainBuy"); err == nil {
			t.Fatal("duplicate purchase")
		}
		e.projectUnionBargain(r, g)
		if Get(r, 19052) != 2 || Get(r, 12051) != 1 || Get(r, 13051) != 1 {
			t.Fatal("client flags incorrect")
		}
		result, err := e.unionBargainQuery(g, "bargainRecord")
		if err != nil || len(result.([]map[string]any)) != 2 {
			t.Fatal("records incomplete")
		}
		now = now.Add(24 * time.Hour)
		if _, err = e.unionBargainCommand(g, peer, "bargainBuy"); err == nil {
			t.Fatal("expired purchase")
		}
		e.projectUnionBargain(r, g)
		if Get(r, 16052) != 0 || Get(r, 12051) != 0 {
			t.Fatal("stale offer projected")
		}
	}
}
