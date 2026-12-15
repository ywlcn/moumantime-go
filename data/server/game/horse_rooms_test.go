package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
)

func TestHorseRoomRoutesAndPeerNotifications(t *testing.T) {
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg}}
	reg := game.New(ctx).Registry
	sessions := []*message.Session{}
	for _, account := range []string{"horse_room_owner", "horse_room_guest"} {
		r, err := store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8006), 1); return nil })
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	call := func(s *message.Session, op string, data any, ok bool) any {
		t.Helper()
		res, err := reg.Dispatch(s, proto.Request{Sequence: 1, Module: "horseRace", Operation: op, Data: data})
		if err != nil || (res.Response.Code == nil) != ok {
			t.Fatalf("%s: %v %v", op, err, res.Response.Code)
		}
		return res.Response.Data
	}
	owner, guest := sessions[0], sessions[1]
	room := call(owner, "createRoom", map[string]any{"multi": int64(1)}, true).(map[string]any)
	call(guest, "joinRoom", map[string]any{"roomId": room["roomId"], "inviter": owner.RoleID, "newPlayer": false, "wechatName": "", "wechatAvatar": ""}, true)
	// An old session must not consume the new connection's queue.
	stale := *owner
	stale.CheckAuth = func() bool { return false }
	if len(reg.DrainPushes(&stale)) != 0 {
		t.Fatal("stale session received room update")
	}
	pushes := reg.DrainPushes(owner)
	if len(pushes) != 1 || pushes[0].OpCode != 720001 {
		t.Fatal("owner did not receive member join", pushes)
	}
	call(owner, "match", map[string]any{"multi": int64(1)}, false)
	call(guest, "prepare", map[string]any{"isPrepare": "true"}, false)
	call(owner, "startRoom", nil, false)
	call(guest, "prepare", map[string]any{"isPrepare": true}, true)
	call(owner, "startRoom", nil, true)
	for _, s := range sessions {
		found := false
		for _, push := range reg.DrainPushes(s) {
			if push.OpCode == 5174101 {
				found = true
			}
		}
		if !found {
			t.Fatal("peer did not receive match start")
		}
		if n := len(reg.DrainPushes(s)); n != 0 {
			t.Fatal("queue replay", n)
		}
	}
	state := call(owner, "enter", nil, true).(map[string]any)
	if state["state"] != int64(2) {
		t.Fatal("reconnect did not recover room")
	}
	r, err := store.LoadOrCreate(owner.Account, func() *storage.Role { return user.Initial(owner.Account) })
	if err != nil || gameplay.Get(r, 9302) != 1 {
		t.Fatal("owner invitation count not persisted", err)
	}
}
