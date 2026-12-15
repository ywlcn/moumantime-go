package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestFourSeaChatRealTeamMembershipAndRevocation(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792980300, 0)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := &message.Context{Store: st, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.RegisterHandlers(reg)
	actors := []*message.Session{}
	for i := int64(1); i <= 2; i++ {
		account := fmt.Sprintf("foursea-chat-%d", i)
		r, er := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
			r.ID = 93000 + i
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 2066), 1)
			return nil
		})
		if er != nil {
			t.Fatal(er)
		}
		actors = append(actors, &message.Session{Account: account, RoleID: r.ID, Authenticated: true})
	}
	var seq int64
	call := func(s *message.Session, module, op string, args map[string]any, success bool) message.Result {
		t.Helper()
		seq++
		if module == "fourSea" {
			args["activityId"] = 866
		}
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: module, Operation: op, Data: args})
		if er != nil || (out.Response.Code == nil) != success {
			t.Fatalf("%s.%s: %#v %v", module, op, out.Response, er)
		}
		return out
	}
	a, b := actors[0], actors[1]
	call(a, "chat", "pull", map[string]any{"roomId": "3-866"}, false)
	for _, s := range actors {
		call(s, "fourSea", "enterAct", map[string]any{}, true)
	}
	call(a, "chat", "pull", map[string]any{"roomId": "3-866"}, true)
	created := call(a, "fourSea", "teamCreate", map[string]any{"teamName": "同舟验证", "firstCreateFlg": true}, true).Response.Data.(map[string]any)
	team := gameconfig.Number(created["teamInfo"].(map[string]any)["teamId"])
	wire := fmt.Sprintf("1004-866,%d", team)
	call(b, "chat", "pull", map[string]any{"roomId": wire}, false)
	call(b, "fourSea", "joinTeam", map[string]any{"teamId": team}, true)
	call(a, "fourSea", "teamApplyAgree", map[string]any{"playerId": b.RoleID}, true)
	for _, s := range actors {
		call(s, "chat", "pull", map[string]any{"roomId": wire}, true)
	}
	if a.ChatRooms[wire].Scope != b.ChatRooms[wire].Scope {
		t.Fatal("same team split")
	}
	call(a, "chat", "send", map[string]any{"roomId": wire, "content": "同行", "contentType": 1}, true)
	got := call(b, "chat", "pull", map[string]any{"roomId": wire}, true).Response.Data.(map[string]any)["msgList"].([]gameplay.ChatMessage)
	if len(got) != 1 || got[0].Content != "同行" {
		t.Fatal("real chat not persisted")
	}
	call(a, "fourSea", "kickOutTeam", map[string]any{"playerId": b.RoleID}, true)
	call(b, "chat", "pull", map[string]any{"roomId": wire}, false)
	call(b, "chat", "send", map[string]any{"roomId": wire, "content": "离队", "contentType": 1}, false)
	if _, err = m.pollChat(b); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.ChatRooms[wire]; ok {
		t.Fatal("revoked subscription retained")
	}
	call(a, "chat", "pull", map[string]any{"roomId": fmt.Sprintf("1004-866,0%d", team)}, false)
	now = now.Add(7 * 24 * time.Hour)
	call(a, "chat", "pull", map[string]any{"roomId": wire}, false)
	call(a, "chat", "pull", map[string]any{"roomId": "3-866"}, false)
}
