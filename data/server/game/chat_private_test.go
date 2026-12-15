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
	"time"
)

func TestPrivateChatOwnershipUnreadAndReconnect(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 6, 0, 0, 0, time.UTC)
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}}
	reg := game.New(ctx).Registry
	sessions := map[string]*message.Session{}
	for i, name := range []string{"private-a", "private-b", "private-c"} {
		r, er := s.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error { r.ID = int64(40001 + i); r.Set(gameplay.Key(2004, 6400), 1); return nil })
		if er != nil {
			t.Fatal(er)
		}
		sessions[name] = &message.Session{Account: name, RoleID: r.ID, Authenticated: true}
	}
	call := func(name, op string, args any, ok bool) message.Result {
		t.Helper()
		out, er := reg.Dispatch(sessions[name], proto.Request{Sequence: 1, Module: "chat", Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %s code=%v error=%v", name, op, out.Response.Code, er)
		}
		return out
	}
	wire := "1019-40001,40002"
	for name := range sessions {
		call(name, "friendUnread", nil, true)
	}
	call("private-c", "pull", map[string]any{"roomId": wire}, false)
	for _, bad := range []string{"1019-40002,40001", "1019-040001,40002", "1019-40001,40001", "1019-40001,40002,40003"} {
		call("private-a", "pull", map[string]any{"roomId": bad}, false)
	}
	args := map[string]any{"roomId": wire, "content": "真实私聊验证", "contentType": int64(1)}
	out := call("private-a", "send", args, true)
	if len(out.Pushes) != 1 {
		t.Fatal("missing sender echo")
	}
	msg := out.Pushes[0].Data.(map[string]any)["dataList"].([]gameplay.ChatMessage)[0]
	if msg.FriendPlayerID != 40002 || msg.SenderID != 40001 {
		t.Fatal("incorrect private wire identity")
	}
	for _, name := range []string{"private-a", "private-b", "private-c"} {
		overview := call(name, "pull", map[string]any{"roomId": "1019-"}, true)
		got := overview.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)
		want := 1
		if name == "private-c" {
			want = 0
		}
		if len(got) != want {
			t.Fatal("private overview leaked or lost stored history")
		}
	}
	call("private-a", "send", map[string]any{"roomId": "1019-", "content": "no target", "contentType": 1}, false)
	call("private-c", "pull", map[string]any{"roomId": "1019-", "roleId": 40001}, false)
	pushes, err := reg.PollPushes(sessions["private-b"])
	if err != nil || len(pushes) != 1 {
		t.Fatal("unsusbcribed recipient missed message", err)
	}
	pushes, err = reg.PollPushes(sessions["private-b"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("duplicate private delivery", err)
	}
	pushes, err = reg.PollPushes(sessions["private-c"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("third-party message leak", err)
	}
	out = call("private-b", "friendUnread", nil, true)
	list := out.Response.Data.(map[string]any)["unreadList"].([]gameplay.ChatUnread)
	if len(list) != 1 || list[0].UnreadCount != 1 || list[0].FriendPlayerID != 40001 {
		t.Fatal("wrong durable unread")
	}
	call("private-c", "clearFriendUnread", map[string]any{"roomId": wire}, false)
	call("private-b", "clearFriendUnread", map[string]any{"roomId": wire}, true)
	sessions["private-b"] = &message.Session{Account: "private-b", RoleID: 40002, Authenticated: true}
	out = call("private-b", "friendUnread", nil, true)
	list = out.Response.Data.(map[string]any)["unreadList"].([]gameplay.ChatUnread)
	if len(list) != 1 || list[0].UnreadCount != 0 {
		t.Fatal("clear unread not durable")
	}
	out = call("private-b", "pull", map[string]any{"roomId": wire}, true)
	if len(out.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 1 {
		t.Fatal("history lost after reconnect")
	}
	now = now.Add(time.Second)
	call("private-a", "send", args, true)
	call("private-c", "send", map[string]any{"roomId": "1019-40002,40003", "content": "另一个会话的新消息", "contentType": int64(1)}, true)
	// Opening A's history before B's next heartbeat must suppress its duplicate,
	// without advancing past C's independent pending message.
	call("private-b", "pull", map[string]any{"roomId": wire}, true)
	call("private-b", "clearFriendUnread", map[string]any{"roomId": wire}, true)
	pushes, err = reg.PollPushes(sessions["private-b"])
	if err != nil || len(pushes) != 1 {
		t.Fatal("pending independent conversation lost", err)
	}
	pending := pushes[0].Data.(map[string]any)["dataList"].([]gameplay.ChatMessage)
	if len(pending) != 1 || pending[0].SenderID != 40003 {
		t.Fatal("history replayed or other conversation dropped")
	}
	out = call("private-b", "friendUnread", nil, true)
	for _, v := range out.Response.Data.(map[string]any)["unreadList"].([]gameplay.ChatUnread) {
		if v.FriendPlayerID == 40001 && v.UnreadCount != 0 {
			t.Fatal("history reread increased unread")
		}
	}
	now = now.Add(time.Second)
	call("private-b", "addBlackPlayer", map[string]any{"playerId": int64(40001), "serverId": int64(1)}, true)
	filtered := call("private-b", "pull", map[string]any{"roomId": "1019-"}, true).Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)
	for _, item := range filtered {
		if item.SenderID == 40001 {
			t.Fatal("overview bypassed blacklist")
		}
	}
	call("private-a", "send", args, false)
	call("private-b", "delPlayerBlack", map[string]any{"playerIdList": []any{int64(40001)}}, true)
	_, err = s.Transaction("private-a", nil, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6400), 0); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call("private-a", "send", args, false)
	_, err = s.Transaction("private-a", nil, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 6400), 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Transaction("private-b", nil, func(r *storage.Role) error { r.Set(1061, 99); return nil })
	if err != nil {
		t.Fatal(err)
	}
	call("private-a", "send", args, false)
	r, err := s.LoadOrCreate("private-a", nil)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := ctx.Engine.ChatScope(r, wire)
	if err != nil {
		t.Fatal(err)
	}
	room, err := s.LoadOrCreate(scope, nil)
	if err != nil {
		t.Fatal(err)
	}
	history, last, err := gameplay.ChatRead(room, 0)
	if err != nil || last != 2 || len(history) != 2 {
		t.Fatal(fmt.Sprintf("refusal mutated private history: %d/%d %v", last, len(history), err))
	}
}
