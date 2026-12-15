package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestSeaChatShareChecksVoyageAndCooldown(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 6, 0, 0, 0, time.UTC)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	owner := &storage.Role{ID: 2, Account: "owner", Attributes: map[string]any{}}
	actor := &storage.Role{ID: 1, Account: "actor", Attributes: map[string]any{}}
	for _, r := range []*storage.Role{owner, actor} {
		r.Set(5001, 29)
		r.Set(3061, now.Unix()-30*86400)
		r.Set(1061, 1)
		r.Set(Key(2004, 6141), 1)
	}
	owner.Set(1052, 88)
	owner.Set(Key(1022, 102001), 1)
	if err = e.SetSeaTeam(owner, 5, []int64{501}, []int64{102001}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaPersonal(owner, "trade", gameconfig.Row{"slotId": 1, "teamType": 5}); err != nil {
		t.Fatal(err)
	}
	s, err := seaState(owner)
	if err != nil {
		t.Fatal(err)
	}
	ship := s.Ships[1]
	scope, err := e.ChatScope(actor, "1-")
	if err != nil {
		t.Fatal(err)
	}
	room := ChatInitial(scope)
	content := fmt.Sprintf("%d|2|88|%s|undefined", ship.ShipID, ship.UUID)
	if _, err = e.ChatSend(room, actor, "1-", content, 15); !IsRefusal(err) {
		t.Fatal("raw share bypass", err)
	}
	msg, err := e.SeaChatShare(room, actor, owner, "1-", content)
	if err != nil || msg.Content != content {
		t.Fatal("valid share", err)
	}
	if Get(actor, Key(12309, 1)) != now.UnixMilli() {
		t.Fatal("share timestamp missing")
	}
	if _, err = e.SeaChatShare(room, actor, owner, "1-", content); !IsRefusal(err) {
		t.Fatal("share cooldown bypass", err)
	}
	now = now.Add(time.Duration(cfg.Constants.N("SEA_TRADE_SHARE_CD")+1) * time.Second)
	owner.Set(1061, 2)
	if _, err = e.SeaChatShare(room, actor, owner, "1-", content); !IsRefusal(err) {
		t.Fatal("cross server share", err)
	}
	owner.Set(1061, 1)
	ship.BattleNum = cfg.Get("SeaTradeShip", ship.ShipID).N("robTimes")
	if err = writePrivate(owner, "seaTrade", s); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaChatShare(room, actor, owner, "1-", content); !IsRefusal(err) {
		t.Fatal("exhausted share", err)
	}
	ship.BattleNum = 0
	ship.EndTime = now.UnixMilli()
	if err = writePrivate(owner, "seaTrade", s); err != nil {
		t.Fatal(err)
	}
	if _, err = e.SeaChatShare(room, actor, owner, "1-", content); !IsRefusal(err) {
		t.Fatal("expired share", err)
	}
	history, last, err := ChatRead(room, 0)
	if err != nil || len(history) != 1 || last != 1 {
		t.Fatal("refusal mutated history", err)
	}
}
