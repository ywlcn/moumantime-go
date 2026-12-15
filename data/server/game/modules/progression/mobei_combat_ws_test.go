package progression

import (
	"encoding/base64"
	"encoding/json"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestMobeiCombatThreeWebSocketConsumers(t *testing.T) {
	f := combatReady(t)
	reg := message.NewRegistry()
	m := &Module{Context: &message.Context{Store: f.a, Engine: f.e, Initialize: user.Initial}}
	m.registerMobeiSignupWorld(reg, f.world, f.unions, f.initU)
	m.registerWorld(reg, f.world, f.unions)
	m.registerFightReplay(reg, f.unions, f.world)
	reg.PollChanges = m.Context.PollChanges
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		i, ok := message.Integer(obj["actor"])
		if !ok || i < 0 || i > 2 {
			return message.Result{Response: proto.Refuse(q.Sequence, "test login")}, nil
		}
		s.Account = f.actors[i].Account
		s.RoleID = f.actors[i].ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	clients := []*websocket.Conn{}
	frames := []map[string]any{}
	request := func(i int, seq int64, mod, op string, data any) map[string]any {
		t.Helper()
		b, e := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if e != nil {
			t.Fatal(e)
		}
		ws := clients[i]
		if e = ws.WriteMessage(websocket.BinaryMessage, b); e != nil {
			t.Fatal(e)
		}
		for {
			ws.SetReadDeadline(time.Now().Add(10 * time.Second))
			_, b, e = ws.ReadMessage()
			if e != nil {
				t.Fatal(e)
			}
			var out map[string]any
			if e = msgpack.Unmarshal(b, &out); e != nil {
				t.Fatal(e)
			}
			frames = append(frames, map[string]any{"actor": i, "op": op, "sequence": seq, "bytes": base64.StdEncoding.EncodeToString(b)})
			if gameplayNumber(out[""]) == seq {
				return out
			}
		}
	}
	for i := 0; i < 3; i++ {
		ws, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}})
		if e != nil {
			t.Fatal(e)
		}
		defer ws.Close()
		clients = append(clients, ws)
		request(i, 1, "user", "login", map[string]any{"actor": i})
		if r := request(i, 2, "mobei", "enter", nil); r["code"] != nil {
			t.Fatal(r)
		}
	}
	request(0, 3, "mobei", "getAwardConfigs", nil)
	for _, q := range []struct {
		seq     int64
		mod, op string
		data    any
	}{
		{20, "mobei", "getAwardConfigs", map[string]any{"x": 1}},
		{21, "mobei", "fight", map[string]any{"slotTid": 999999}},
		{22, "mobei", "fightConfirm", map[string]any{"action": 3}},
		{23, "mobei", "settleAward", nil},
		{24, "rank", "getServerRoleRank", map[string]any{"tid": 500, "count": 201, "local": true}},
		{25, "mobei", "getFightResultList", map[string]any{"playerId": f.actors[2].ID}},
	} {
		if r := request(0, q.seq, q.mod, q.op, q.data); r["code"] == nil {
			t.Fatal("expected refusal", q.op, r)
		}
	}
	preview := request(0, 4, "mobei", "fight", map[string]any{"slotTid": 101})
	if preview["code"] != nil {
		t.Fatal(preview)
	}
	data := preview["data"].(map[string]any)
	result := data["result"].(map[string]any)
	id := result["reportId"].(string)
	if r := request(0, 5, "mobei", "fightConfirm", map[string]any{"action": 2}); r["code"] != nil {
		t.Fatal(r)
	}
	for _, tid := range []int{500, 501} {
		if r := request(0, int64(tid), "rank", "getServerRoleRank", map[string]any{"tid": tid, "count": 100, "local": true}); r["code"] != nil {
			t.Fatal(r)
		}
	}
	if r := request(0, 6, "mobei", "getFightResultList", map[string]any{"playerId": f.actors[0].ID}); r["code"] != nil {
		t.Fatal(r)
	}
	if r := request(1, 7, "fightReplay", "queryReplay", map[string]any{"uuid": id}); r["code"] != nil {
		t.Fatal("own teammate replay", r)
	}
	if r := request(2, 8, "fightReplay", "queryReplay", map[string]any{"uuid": id}); r["code"] == nil {
		t.Fatal("enemy replay leaked")
	}
	if r := request(2, 9, "mobei", "getSelfTeam", nil); r["code"] != nil {
		t.Fatal("refusal disconnected", r)
	}
	_, err := f.a.Transaction(f.actors[1].Account, func() *storage.Role { return f.actors[1] }, func(r *storage.Role) error { r.Set(1061, 2); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = clients[2].WriteMessage(websocket.BinaryMessage, []byte{0xa1, 'p'}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		clients[2].SetReadDeadline(time.Now().Add(10 * time.Second))
		_, b, e := clients[2].ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		var out map[string]any
		if e = msgpack.Unmarshal(b, &out); e != nil {
			t.Fatal(e)
		}
		frames = append(frames, map[string]any{"actor": 2, "op": "heartbeat", "sequence": 0, "bytes": base64.StdEncoding.EncodeToString(b)})
		if i == 1 {
			if gameplayNumber(out["opCode"]) != 50350201 {
				t.Fatal("missing invalidated slot push", out)
			}
			found := false
			for _, raw := range out["data"].(map[string]any)["playerList"].([]any) {
				p := raw.(map[string]any)
				if gameplayNumber(p["slotTid"]) == 102 && gameplayNumber(p["hpCount"]) == 0 && gameplayNumber(p["playerId"]) == 0 {
					found = true
				}
			}
			if !found {
				t.Fatal("invalidated opponent still live", out)
			}
		}
	}
	if r := request(2, 26, "mobei", "fight", map[string]any{"slotTid": 102}); r["code"] == nil {
		t.Fatal("cross-server opponent allowed")
	}
	f.now = f.now.Add(6 * time.Hour)
	if r := request(0, 10, "mobei", "getBaseData", nil); r["code"] != nil {
		t.Fatal(r)
	}
	if r := request(0, 11, "mobei", "settleAward", nil); r["code"] != nil {
		t.Fatal(r)
	}
	if dest := os.Getenv("MOBEI_COMBAT_WIRE_OUT"); dest != "" {
		b, e := json.Marshal(frames)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(dest, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
