package progression

import (
	"encoding/json"
	"os"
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

func TestTransportExactActivityChatRoute(t *testing.T) {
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
	account := "transport-chat-route"
	r, err := st.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.Set(gameplay.Key(2004, 8012), 1)
		r.Set(1061, 1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := message.NewRegistry()
	(&Module{Context: &message.Context{Store: st, Engine: e, Initialize: user.Initial}}).registerChat(reg)
	s := &message.Session{Account: account, RoleID: r.ID, Authenticated: true}
	var seq int64
	pull := func(wire string, want bool) map[string]any {
		t.Helper()
		seq++
		out, er := reg.Dispatch(s, proto.Request{Sequence: seq, Module: "chat", Operation: "pull", Data: map[string]any{"roomId": wire}})
		if er != nil || (out.Response.Code == nil) != want {
			t.Fatal(wire, out, er)
		}
		if !want {
			return nil
		}
		raw, er := msgpack.Marshal(out.Response)
		if er != nil {
			t.Fatal(er)
		}
		var packet map[string]any
		if er = msgpack.Unmarshal(raw, &packet); er != nil {
			t.Fatal(er)
		}
		data := packet["data"].(map[string]any)
		if _, ok := data["msgList"].([]any); !ok {
			t.Fatal("native msgList missing", packet)
		}
		return data
	}
	data := pull("3-847", true)
	first := s.ChatRooms["3-847"].Scope
	if out := os.Getenv("TRANSPORT_CHAT_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(data)
		if err := os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, wire := range []string{"3-0847", "3-847,1", "3-847-", "3-837", "1004-847,1"} {
		pull(wire, false)
	}
	change := func(id, value int64) {
		var er error
		r, er = st.Transaction(account, nil, func(r *storage.Role) error { r.Set(id, value); return nil })
		if er != nil {
			t.Fatal(er)
		}
	}
	change(gameplay.Key(2004, 8012), 0)
	pull("3-847", false)
	change(gameplay.Key(2004, 8012), 1)
	change(1061, 0)
	pull("3-847", false)
	change(1061, 2)
	pull("3-847", true)
	if s.ChatRooms["3-847"].Scope == first {
		t.Fatal("cross-server scope leaked")
	}
	change(1061, 1)
	now = now.AddDate(0, 0, 6)
	pull("3-847", true)
	if s.ChatRooms["3-847"].Scope != first {
		t.Fatal("display period changed scope")
	}
	now = now.AddDate(0, 0, 1)
	pull("3-847", true)
	if s.ChatRooms["3-847"].Scope == first {
		t.Fatal("new period reused scope")
	}
	if _, err := e.ChatSend(gameplay.ChatInitial(first), r, "3-847", "stale-room-test", 1); !gameplay.IsRefusal(err) {
		t.Fatal("stale room accepted", err)
	}
}
