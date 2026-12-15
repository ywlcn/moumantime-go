package progression

import (
	"testing"
	"time"

	"github.com/vmihailenco/msgpack/v5"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func TestFeastExactActivityChatRoute(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 10, 26, 4, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	account := "feast-chat-route"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error { r.Set(gameplay.Key(2004, 8013), 1); r.Set(1061, 1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}).registerChat(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	var seq int64
	pull := func(wire string, ok bool) {
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "chat", Operation: "pull", Data: map[string]any{"roomId": wire}})
		if er != nil || (out.Response.Code == nil) != ok {
			t.Fatal(wire, out, er)
		}
		if ok {
			raw, er := msgpack.Marshal(out.Response)
			if er != nil {
				t.Fatal(er)
			}
			var packet map[string]any
			if er = msgpack.Unmarshal(raw, &packet); er != nil {
				t.Fatal(er)
			}
			if _, ok := packet["data"].(map[string]any)["msgList"].([]any); !ok {
				t.Fatal("native msgList missing", packet)
			}
		}
	}
	pull("3-854", true)
	first := s.ChatRooms["3-854"].Scope
	for _, wire := range []string{"3-0854", "3-854,1", "3-854-", "3-855", "1004-854,1"} {
		pull(wire, false)
	}
	change := func(id, value int64) {
		var er error
		r, er = st.Transaction(account, nil, func(r *storage.Role) error { r.Set(id, value); return nil })
		if er != nil {
			t.Fatal(er)
		}
	}
	change(gameplay.Key(2004, 8013), 0)
	pull("3-854", false)
	change(gameplay.Key(2004, 8013), 1)
	change(1061, 0)
	pull("3-854", false)
	change(1061, 2)
	pull("3-854", true)
	if s.ChatRooms["3-854"].Scope == first {
		t.Fatal("cross-server scope leaked")
	}
	change(1061, 1)
	// Sunday is still the published display/settlement period, so read access remains.
	now = now.AddDate(0, 0, 6)
	pull("3-854", true)
	if s.ChatRooms["3-854"].Scope != first {
		t.Fatal("visible settlement period lost room")
	}
	now = now.AddDate(0, 0, 1)
	pull("3-854", true)
	if s.ChatRooms["3-854"].Scope == first {
		t.Fatal("new period reused expired scope")
	}
	// The wire ID names the current instance; an old scope cannot receive a send.
	if _, er := e.ChatSend(gameplay.ChatInitial(first), r, "3-854", "stale-room-test", 1); !gameplay.IsRefusal(er) {
		t.Fatal("expired room accepted", er)
	}
}
