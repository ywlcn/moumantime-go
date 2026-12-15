package user

import (
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestLuckCardLoginRestoresRealWorldAndPhysicalInventory(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := storage.New(t.TempDir())
	defer store.Close()
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC) }}
	acc := "luck-login"
	world := gameplay.LuckCardWorldAccount(1)
	makers := map[string]func() *storage.Role{acc: func() *storage.Role { return Initial(acc) }, world: func() *storage.Role { return gameplay.LuckCardWorldInitial(world) }}
	rs, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		r := rs[acc]
		r.Set(1061, 1)
		r.Set(gameplay.Key(2004, 5201), 1)
		if _, er := e.LuckCard(rs[world], r, "awardFire", gameconfig.Row{"id": int64(1)}); er != nil {
			return er
		}
		_, er := e.LuckCard(rs[world], r, "openFire", gameconfig.Row{"num": int64(1)})
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	m := &Module{Context: &message.Context{Store: store, Engine: e, Initialize: Initial}}
	r, data, err := m.luckCardLogin(rs[acc])
	if err != nil {
		t.Fatal(err)
	}
	snap := data.(map[string]any)
	cards := snap["cardList"].([]gameplay.LuckCardPair)
	if len(cards) == 0 || snap["baoZhuNum"] != int64(0) || gameplay.Get(r, 1141) != 1 || len(snap["awardLittlePeopleIdList"].([]int64)) != 1 {
		t.Fatal("login lost committed card/visitor state", snap)
	}
}
