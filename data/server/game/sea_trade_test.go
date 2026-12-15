package game_test

import (
	"fmt"
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestSeaTradeFormationRoutesAndAtomicRefusal(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	e := &gameplay.Engine{Config: cfg}
	name := "sea-route"
	initial := func() *storage.Role { return user.Initial(name) }
	g1, g2 := cfg.Tables["Giant"][0].N("tid"), cfg.Tables["Giant"][1].N("tid")
	r, err := s.Transaction(name, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6141), 1)
		r.Set(gameplay.Key(1022, g1), 1)
		r.Set(gameplay.Key(1022, g2), 1)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := game.New(&message.Context{Store: s, Initialize: user.Initial, Engine: e}).Registry
	session := &message.Session{Account: name, RoleID: r.ID, Authenticated: true}
	call := func(mod, op string, args any, ok bool) {
		t.Helper()
		res, er := reg.Dispatch(session, proto.Request{Sequence: 1, Module: mod, Operation: op, Data: args})
		if er != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("%s %s %v %v", mod, op, res.Response.Code, er)
		}
	}
	formation := func(second int64) map[string]any {
		return map[string]any{"etypeList": []any{int64(5), int64(6)}, "teamTidList": []any{[]any{int64(501)}, []any{int64(601)}}, "giantTidList": []any{[]any{g1}, []any{second}}}
	}
	call("seaTrade", "quickFormation", formation(g1), false)
	r, err = s.LoadOrCreate(name, initial)
	if err != nil || gameplay.Get(r, gameplay.Key(1024, 501)) != 0 {
		t.Fatal("failed batch leaked first team", err)
	}
	call("seaTrade", "quickFormation", formation(g2), true)
	call("seaTrade", "trade", map[string]any{"slotId": int64(1), "teamType": int64(5)}, true)
	call("giant", "setTeamGiant", map[string]any{"etype": int64(5), "teamTidList": []any{int64(501)}, "giantTidList": []any{g2}}, false)
	call("seaTrade", "quickFormation", formation(g2), false)
	call("seaTrade", "getReward", map[string]any{"slotId": int64(1)}, false)
	call("seaTrade", "getShipInfo", nil, true)
	call("seaTrade", "pveFight", map[string]any{"win": true}, false)
	_, err = s.Transaction(name, initial, func(r *storage.Role) error {
		r.Set(gameplay.Key(1024, 1), g1)
		r.Set(gameplay.Key(10022, g1), 1000000000)
		r.Set(gameplay.Key(11022, g1), 1000000000)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call("seaTrade", "pveFight", nil, true)
	call("seaTrade", "pveFight", nil, false)
	res, err := reg.Dispatch(session, proto.Request{Sequence: 2, Module: "seaTrade", Operation: "getShipInfo"})
	if err != nil || res.Response.Code != nil {
		t.Fatal("read voyage", err)
	}
	ship := res.Response.Data.(map[string]any)["list"].([]*gameplay.SeaShip)[0]
	ownerID := r.ID
	ownerServer := gameplay.Get(r, 1061)
	attacker := "sea-route-attacker"
	ar, err := s.Transaction(attacker, func() *storage.Role { return user.Initial(attacker) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 6141), 1)
		r.Set(gameplay.Key(1022, g1), 1)
		r.Set(gameplay.Key(1024, 1), g1)
		r.Set(gameplay.Key(10022, g1), 1000000000)
		r.Set(gameplay.Key(11022, g1), 1000000000)
		return e.Sync(r)
	})
	if err != nil {
		t.Fatal(err)
	}
	session = &message.Session{Account: attacker, RoleID: ar.ID, Authenticated: true}
	call("seaTrade", "getMatchList", nil, true)
	share := map[string]any{"roomId": "1-", "contentType": int64(15), "content": fmt.Sprintf("%d|%d|null|%s|undefined", ship.ShipID, ownerID, ship.UUID)}
	call("chat", "send", map[string]any{"roomId": "1-", "contentType": int64(15), "content": fmt.Sprintf("%d|%d|null|%s|伪造船主", ship.ShipID, ownerID, ship.UUID)}, false)
	call("chat", "send", share, true)
	call("chat", "send", share, false)
	sharedHistory, er := reg.Dispatch(session, proto.Request{Sequence: 2, Module: "chat", Operation: "pull", Data: map[string]any{"roomId": "1-"}})
	if er != nil || sharedHistory.Response.Code != nil {
		t.Fatal("shared history", er)
	}
	sharedMessages := sharedHistory.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)
	if len(sharedMessages) != 1 || sharedMessages[0].ContentType != 15 || sharedMessages[0].Content != fmt.Sprintf("%d|%d|0|%s|undefined", ship.ShipID, ownerID, ship.UUID) {
		t.Fatal("unverified share content persisted")
	}
	call("other", "getOtherGiantInfo", map[string]any{"roleId": ownerID, "serverId": ownerServer}, true)
	call("other", "getOtherGiantInfo", map[string]any{"roleId": ownerID, "serverId": ownerServer + 1}, false)
	fight := map[string]any{"targetPlayerId": ownerID, "uuid": ship.UUID, "teamType": ship.TeamType, "unionId": nil, "revengeBattleTime": int64(0)}
	call("seaTrade", "fight", fight, true)
	call("seaTrade", "getBattleRecord", nil, true)
	call("seaTrade", "shipRecord", map[string]any{"uuid": ship.UUID}, true)
	fight["teamType"] = int64(8)
	call("seaTrade", "fight", fight, false)
}
