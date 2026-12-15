package progression

import (
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"testing"
	"time"
)

func TestTeamPveNextWSRefusalAndSweepPush(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1800000000)
	day := (now + 28800) / 86400
	now = (day-(day+3)%7)*86400 - 28800 + 11*3600
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return time.Unix(now, 0) }}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	m := &Module{Context: ctx}
	reg := message.NewRegistry()
	world := fmt.Sprint("\x00system/pve-next-ws-", time.Now().UnixNano())
	m.registerTeamPveLobbyWorld(reg, world)
	reg.Register("rank", "getServerRoleRank", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.teamPveNextRequest(s, q, "rank", world)
	})
	account := "pve-next-ws"
	id := int64(8201)
	_, err = store.Transaction(account, func() *storage.Role { return user.Initial(account) }, func(r *storage.Role) error {
		r.ID = id
		r.Set(1061, 8201)
		for _, row := range cfg.Tables["Leader"] {
			if row.N("leader_age") == 601 {
				r.Set(5001, row.N("tid"))
				break
			}
		}
		r.Set(5020, now)
		r.Set(gameplay.Key(2004, 6015), 1)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(2022, 102001), 1)
		if err := e.Sync(r); err != nil {
			return err
		}
		e.TeamPveDaily(r)
		r.Set(6301, 21)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		s.Account = account
		s.RoleID = id
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence}}, nil
	})
	srv := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1), http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	seq := int64(0)
	call := func(mod, op string, data any, want bool) proto.Response {
		t.Helper()
		seq++
		b, err := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err = conn.WriteMessage(websocket.BinaryMessage, b); err != nil {
			t.Fatal(err)
		}
		for {
			conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			_, b, err = conn.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err = msgpack.Unmarshal(b, &fields); err != nil {
				t.Fatal(err)
			}
			n, _ := message.Integer(fields[""])
			out := proto.Response{Sequence: n, Code: fields["code"], Data: fields["data"]}
			if out.Sequence != seq {
				continue
			}
			if (out.Code == nil) != want {
				t.Fatal(op, out.Code)
			}
			return out
		}
	}
	call("user", "login", nil, true)
	call("teamPve", "rankRewardList", map[string]any{"forged": 1}, false)
	rewards := call("teamPve", "rankRewardList", nil, true)
	b, _ := msgpack.Marshal(rewards.Data)
	var reward struct {
		RewardList []struct {
			StartRank int64 `msgpack:"startRank"`
			EndRank   int64 `msgpack:"endRank"`
			AwardData []struct {
				ID    int64 `msgpack:"id"`
				Count int64 `msgpack:"count"`
			} `msgpack:"awardData"`
		} `msgpack:"rewardList"`
	}
	if err = msgpack.Unmarshal(b, &reward); err != nil || len(reward.RewardList) != 1 || len(reward.RewardList[0].AwardData) != 1 || reward.RewardList[0].AwardData[0].ID < 1 {
		t.Fatal("original reward slot consumer", err)
	}
	call("rank", "getServerRoleRank", map[string]any{"tid": 1901, "count": 100, "local": true}, false)
	call("rank", "getServerRoleRank", map[string]any{"tid": 1901, "count": 100, "local": false}, true)
	call("teamPve", "gainRankAward", nil, false)
	call("teamPve", "teamCreate", map[string]any{"teamName": "原生扫荡链"}, true)
	giants := make([]any, 25)
	for i := range giants {
		giants[i] = map[string]any{"playerId": 0, "tid": 0}
	}
	giants[0] = map[string]any{"playerId": id, "tid": 102001}
	pets := []any{map[string]any{"playerId": 0, "petTid": 0}, map[string]any{"playerId": 0, "petTid": 0}, map[string]any{"playerId": 0, "petTid": 0}}
	ploys := []any{map[string]any{"playerId": 0, "ployTid": 0}, map[string]any{"playerId": 0, "ployTid": 0}, map[string]any{"playerId": 0, "ployTid": 0}}
	call("teamPve", "embattle", map[string]any{"giantList": giants, "petList": pets, "ployList": ploys, "carTid": 0}, true)
	call("teamPve", "teamLock", nil, true)
	call("teamPve", "sweep", nil, true)
	session := &message.Session{Account: account, RoleID: id, Authenticated: true}
	found := false
	for _, p := range ctx.Drain(session) {
		if p.OpCode == 601555 {
			t.Fatal("sweep invented battle push")
		}
		if p.OpCode == 601551 {
			if notice, ok := p.Data.(*gameplay.TeamPveLobbyPush); ok && notice.SyncType == 3 {
				found = true
				if notice.Team.Storey != 11 {
					t.Fatal("wrong swept floors")
				}
			}
		}
	}
	if !found {
		t.Fatal("sweep syncType3 missing")
	}
	call("teamPve", "sweep", nil, false)
	call("teamPve", "rankRewardList", nil, true)
}
