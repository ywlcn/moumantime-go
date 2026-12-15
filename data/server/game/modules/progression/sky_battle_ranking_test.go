package progression

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	rolemod "shiguang/game/modules/role"
	"shiguang/game/modules/user"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSkyBattleRankingWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 20, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if config := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); config != "" {
		store, err = storage.OpenConfig(config)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	prefix := fmt.Sprintf("sky-rank-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 8029), r.Account == account)
			r.Set(1061, 1)
			r.Set(gameplay.Key(13005, 179001), 10)
			r.Set(gameplay.Key(2005, 179001), 10)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
			if er := e.Sync(r); er != nil {
				return er
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerSkyBattleTeam(reg, world)
	m.registerSkyBattleRooms(reg, world)

	for _, op := range []string{"getRank", "rankState", "getRankReward", "getCommonRankReward"} {
		reg.Register("activity", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.skyBattleRanking(s, q, world, op)
		})
	}
	reg.Register("rank", "list", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.skyBattleRanking(s, q, world, "list")
	})
	reg.Register("activity", "detail", func(s *message.Session, q proto.Request) (message.Result, error) {
		return ctx.Mutate(s, q, func(r *storage.Role) (any, error) {
			d, er := e.SkyBattleDetail(r)
			return map[string]any{"activity": d}, er
		})
	})
	(&rolemod.Module{Context: ctx}).RegisterHandlers(reg)

	reg.PollChanges = ctx.PollChanges
	reg.DrainPushes = ctx.Drain
	reg.BroadcastResult = ctx.BroadcastResult
	// Dedicated test ticket route binds only the two pre-created isolated accounts.
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		account, _ := obj["token"].(string)
		r := roles[account]
		if r == nil || account == world {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid test ticket")}, nil
		}
		s.Account = account
		s.RoleID = r.ID
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": r.ID}}}, nil
	})
	var handlers sync.WaitGroup
	gatewayHandler := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gatewayHandler.ServeHTTP(w, r)
	}))
	defer server.Close()
	// All client closes below execute before this wait; server.Close ignores
	// Hijacked WebSockets, which may still drain state after their last response.
	defer handlers.Wait()
	write := func(c *websocket.Conn, v any) {
		t.Helper()
		raw, err := msgpack.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err = c.WriteMessage(websocket.BinaryMessage, raw); err != nil {
			t.Fatal(err)
		}
	}
	read := func(c *websocket.Conn) map[string]any {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		d := msgpack.NewDecoder(bytes.NewReader(raw))
		d.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
			n, err := d.DecodeMapLen()
			if err != nil {
				return nil, err
			}
			m := map[string]any{}
			for i := 0; i < n; i++ {
				k, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				v, err := d.DecodeInterface()
				if err != nil {
					return nil, err
				}
				m[fmt.Sprint(k)] = v
			}
			return m, nil
		})
		out := map[string]any{}
		if err = d.Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == seq {
				return v
			}
		}
	}
	connect := func(account string) *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1), http.Header{"Origin": []string{server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		write(c, map[string]any{"": int64(1), "mod": "user", "op": "login", "data": map[string]any{"token": account}})
		if v := response(c, 1); v["code"] != nil {
			t.Fatal(v)
		}
		return c
	}
	a, b := connect(account), connect(peer)
	defer a.Close()
	defer b.Close()
	seq := int64(2)
	wires := map[string]string{}

	other := func(c *websocket.Conn, mod, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatal(mod, op, v)
		}
		if want {
			raw, _ := msgpack.Marshal(v)
			wires[mod+"."+op] = base64.StdEncoding.EncodeToString(raw)
		}
		return v
	}

	other(a, "skyBattle", "createTeam", map[string]any{"activityId": int64(805), "teamName": "排行实测队"}, true)
	now = time.Date(2026, 10, 21, 2, 0, 0, 0, time.UTC)
	other(a, "skyBattle", "getRoomList", map[string]any{"activityId": int64(805), "zoneId": int64(1), "timeId": int64(3)}, true)
	now = time.Date(2026, 10, 23, 2, 0, 0, 0, time.UTC)
	other(a, "skyBattle", "getRoomList", map[string]any{"activityId": int64(805), "zoneId": int64(1), "timeId": int64(5)}, true)
	other(a, "activity", "getRankReward", map[string]any{"activityId": int64(805), "rankTid": int64(2310)}, false)
	now = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	before := other(a, "activity", "detail", map[string]any{"activityId": int64(805)}, true)
	rank := other(a, "rank", "list", map[string]any{"activityId": int64(805), "rankType": int64(2310), "bigRankType": int64(1)}, true)
	legacy := other(a, "activity", "getRank", map[string]any{"activityId": int64(805), "rankTid": int64(2310), "count": int64(10)}, true)
	if gameconfig.Number(legacy["data"].(map[string]any)["myRank"]) != 1 {
		t.Fatal("legacy getRank shape")
	}
	state := other(a, "activity", "rankState", map[string]any{"activityId": int64(805), "rankType": int64(2311), "param": "1"}, true)
	award := other(a, "activity", "getRankReward", map[string]any{"activityId": int64(805), "rankTid": int64(2310)}, true)
	finalAward := other(a, "activity", "getRankReward", map[string]any{"activityId": int64(805), "rankTid": int64(2311)}, true)
	other(a, "activity", "getCommonRankReward", map[string]any{"activityId": int64(805), "rankType": int64(2311), "param": "1"}, false)
	other(a, "rank", "list", map[string]any{"activityId": int64(805), "rankType": int64(2311), "bigRankType": int64(2)}, false)
	other(b, "activity", "getRankReward", map[string]any{"activityId": int64(805), "rankTid": int64(2310)}, false)
	c := connect(account)
	defer c.Close()
	after := other(c, "activity", "rankState", map[string]any{"activityId": int64(805), "rankType": int64(2310)}, true)
	if after["data"].(map[string]any)["reward"] != true {
		t.Fatal("rank claim lost")
	}
	if file := os.Getenv("SKY_RANK_WIRE_OUT"); file != "" {
		raw, _ := json.Marshal(map[string]any{"legacy": legacy, "detail": before, "rank": rank, "state": state, "award": award, "finalAward": finalAward, "after": after})
		if er := os.WriteFile(file, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
