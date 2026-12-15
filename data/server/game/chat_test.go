package game_test

import (
	"shiguang/game"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestChatHistoryIncrementalDeliveryAndUnionIsolation(t *testing.T) {
	s, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cfg, err := gameconfig.Load("../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	ctx := &message.Context{Store: s, Initialize: user.Initial, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}}
	reg := game.New(ctx).Registry
	sessions := map[string]*message.Session{}
	for i, name := range []string{"chat-a", "chat-b", "chat-c"} {
		r, err := s.Transaction(name, func() *storage.Role { return user.Initial(name) }, func(r *storage.Role) error { r.Set(1052, 100+int64(i/2)); return nil })
		if err != nil {
			t.Fatal(err)
		}
		sessions[name] = &message.Session{Account: name, RoleID: r.ID, Authenticated: true}
	}
	call := func(name, op string, args map[string]any, ok bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(sessions[name], proto.Request{Sequence: 1, Module: "chat", Operation: op, Data: args})
		if err != nil || (out.Response.Code == nil) != ok {
			t.Fatalf("%s %s code=%v err=%v", name, op, out.Response.Code, err)
		}
		return out
	}
	for name := range sessions {
		out := call(name, "pull", map[string]any{"roomId": "2-"}, true)
		if len(out.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 0 {
			t.Fatal("initial room not empty")
		}
	}
	out := call("chat-a", "send", map[string]any{"roomId": "2-", "content": "联盟隔离验收", "contentType": int64(1)}, true)
	if len(out.Pushes) != 1 || out.Pushes[0].OpCode != 111 {
		t.Fatal("sender echo missing")
	}
	pushes, err := reg.PollPushes(sessions["chat-b"])
	if err != nil || len(pushes) != 1 {
		t.Fatal("peer notification", err)
	}
	msg := pushes[0].Data.(map[string]any)["dataList"].([]gameplay.ChatMessage)[0]
	if msg.Content != "联盟隔离验收" || msg.SendTime != now.UnixMilli() || msg.SenderID != sessions["chat-a"].RoleID {
		t.Fatal("wrong wire fields")
	}
	pushes, err = reg.PollPushes(sessions["chat-b"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("duplicate delivery", err)
	}
	pushes, err = reg.PollPushes(sessions["chat-c"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("cross union leak", err)
	}
	call("chat-a", "send", map[string]any{"roomId": "2-", "content": "重复", "contentType": int64(1)}, false)
	call("chat-a", "send", map[string]any{"roomId": "2-101", "content": "伪造联盟", "contentType": int64(1)}, false)
	call("chat-a", "send", map[string]any{"roomId": "2-", "content": strings.Repeat("长", 81), "contentType": int64(1)}, false)
	call("chat-a", "send", map[string]any{"roomId": "2-", "content": "奖励", "contentType": int64(20)}, false)
	now = now.Add(time.Second)
	call("chat-b", "addBlackPlayer", map[string]any{"playerId": sessions["chat-a"].RoleID, "serverId": int64(1)}, true)
	blackHistory := call("chat-b", "pull", map[string]any{"roomId": "2-"}, true)
	if len(blackHistory.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 0 {
		t.Fatal("blacklisted history visible")
	}
	call("chat-a", "send", map[string]any{"roomId": "2-", "content": "退出前新消息", "contentType": int64(1)}, true)
	pushes, err = reg.PollPushes(sessions["chat-b"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("blacklisted live message visible", err)
	}
	call("chat-b", "delPlayerBlack", map[string]any{"playerIdList": []any{sessions["chat-a"].RoleID}}, true)
	visibleHistory := call("chat-b", "pull", map[string]any{"roomId": "2-"}, true)
	if len(visibleHistory.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 2 {
		t.Fatal("unblocked history missing")
	}
	now = now.Add(time.Second)
	call("chat-a", "send", map[string]any{"roomId": "2-", "content": "切盟前待投递", "contentType": int64(1)}, true)
	_, err = s.Transaction("chat-b", nil, func(r *storage.Role) error { r.Set(1052, 101); return nil })
	if err != nil {
		t.Fatal(err)
	}
	pushes, err = reg.PollPushes(sessions["chat-b"])
	if err != nil || len(pushes) != 0 || len(sessions["chat-b"].ChatRooms) != 0 {
		t.Fatal("stale membership delivered", err)
	}
	sessions["chat-a"].ChatRooms = nil
	out = call("chat-a", "pull", map[string]any{"roomId": "2-"}, true)
	if len(out.Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)) != 3 {
		t.Fatal("reconnect history")
	}
	sessions["chat-a"].CheckAuth = func() bool { return false }
	pushes, err = reg.PollPushes(sessions["chat-a"])
	if err != nil || len(pushes) != 0 {
		t.Fatal("stale session notification")
	}
}
