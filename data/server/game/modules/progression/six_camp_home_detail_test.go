package progression

import (
	"bytes"
	"encoding/json"

	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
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

func TestSixCampHomeDetailWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	var store *storage.Store
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		store, err = storage.OpenConfig(p)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prefix := fmt.Sprintf("six-reports-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		for _, a := range []string{account, peer} {
			rs[a].Set(gameplay.Key(2004, 1034), true)
			rs[a].Set(gameplay.Key(2021, 1), 101)
			rs[a].Set(gameplay.Key(55099, 1), 10000)
		}
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Leader: rs[account].ID, Members: map[int64]gameplay.UnionMember{rs[account].ID: {ID: rs[account].ID, Account: account}, rs[peer].ID: {ID: rs[peer].ID, Account: peer}}}}}
		raw, er := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: user.Initial}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampBase(reg, world)
	m.registerSixCampMilitary(reg, world)
	m.registerSixCampMovement(reg, world)
	m.registerSixCampTiles(reg, world)
	m.registerSixCampBattle(reg, world)
	m.registerSixCampReports(reg, world)
	m.registerSixCampHome(reg, world)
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
	gw := &gateway.Gateway{Registry: reg}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer func() { server.Close(); handlers.Wait() }()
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
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		write(c, map[string]any{"": seq, "mod": "sixCamp", "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatalf("%s: %+v", op, v)
		}
		return v
	}
	entry := map[string]any{"activityId": 812, "floorId": 10000, "groupId": 1}
	args := map[string]any{"activityId": 812}
	call(a, "enter", entry, true)
	call(b, "enter", entry, true)
	data := func(v map[string]any) map[string]any { return v["data"].(map[string]any) }
	initial := data(call(a, "plotInfo", args, true))
	if gameconfig.Number(initial["exp"]) != 0 || len(initial["noticeInfo"].([]any)) != 0 {
		t.Fatal("fabricated initial plots")
	}
	call(a, "receiveReputationReward", args, false)
	now = now.Add(100 * time.Minute)
	fame := data(call(a, "reputationInfo", args, true))
	cities := fame["cityList"].([]any)
	if len(cities) != 1 || gameconfig.Number(cities[0].(map[string]any)["num"]) != 100 {
		t.Fatal("actual home-city production wrong", fame)
	}
	call(a, "receiveReputationReward", args, true)
	peerFame := data(call(b, "reputationInfo", args, true))
	if gameconfig.Number(peerFame["cityList"].([]any)[0].(map[string]any)["num"]) != 100 {
		t.Fatal("query order stole peer fame")
	}
	call(b, "receiveReputationReward", args, true)
	call(a, "receiveReputationReward", args, false)
	plot := map[string]any{"activityId": 812, "plotId": 110193, "sendNum": 100}
	sent := data(call(a, "sendPlot", plot, true))
	if len(sent["awardData"].(map[string]any)["ids"].([]any)) != 1 {
		t.Fatal("missing actual send award")
	}
	state := data(call(b, "plotInfo", args, true))
	notice := state["noticeInfo"].([]any)[0].(map[string]any)
	if gameconfig.Number(state["exp"]) != 100 || notice["status"] == int64(1) {
		t.Fatal("actual plot production absent")
	}
	id := notice["id"].(string)
	call(b, "getSendPlotReward", map[string]any{"activityId": 812, "id": id}, true)
	call(b, "getSendPlotReward", map[string]any{"activityId": 812, "id": id}, false)
	call(a, "getSendPlotReward", map[string]any{"activityId": 812, "id": id}, false)
	call(b, "getSendPlotReward", map[string]any{"activityId": 812, "id": "0"}, false)
	call(a, "getBoxReward", args, true)
	call(a, "getBoxReward", args, false)
	call(b, "getBoxReward", args, true)
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		_, er := e.SixCampHome(rs[world], rs[account], "sendPlot", gameconfig.Row{"activityId": 812, "plotId": 110193, "sendNum": 1})
		if er != nil {
			return er
		}
		return fmt.Errorf("abort real plot")
	})
	if err == nil {
		t.Fatal("rollback missing")
	}
	state = data(call(a, "plotInfo", args, true))
	if gameconfig.Number(state["exp"]) != 101 || len(state["noticeInfo"].([]any)) != 1 {
		t.Fatal("rolled back plot leaked")
	}
	call(a, "sendPlot", map[string]any{"activityId": 812, "plotId": 110193, "sendNum": 1}, true)
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(peer)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "sixCamp", "op": "getSendPlotReward", "data": map[string]any{"activityId": 812, "id": "2"}})
	}
	wins := 0
	for i, c := range windows {
		if response(c, int64(1000+i))["code"] == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatal("duplicate plot consultation", wins)
	}
	record := data(call(a, "sendPlotRecord", args, true))
	if len(record["sendPlotRecordList"].([]any)) != 1 {
		t.Fatal("missing actual send record")
	}
	b.Close()
	b2 := connect(peer)
	defer b2.Close()
	call(b2, "enter", entry, true)
	call(b2, "getSendPlotReward", map[string]any{"activityId": 812, "id": "2"}, false)
	state = data(call(b2, "plotInfo", args, true))
	if gameconfig.Number(state["exp"]) != 103 || gameconfig.Number(state["plotCount"]) != 2 {
		t.Fatal("home persistence mismatch", state)
	}
	now = now.Add(time.Hour)
	_, err = store.Transaction(world, makers[world], func(shared *storage.Role) error {
		u, er := gameplay.ReadUnions(shared)
		if er != nil {
			return er
		}
		member := u.Guilds[71].Members[roles[peer].ID]
		member.Joined = now.Unix()
		u.Guilds[71].Members[roles[peer].ID] = member
		raw, er := json.Marshal(u)
		shared.Data["unions"] = raw
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	call(b2, "enter", entry, true)
	rejoined := data(call(b2, "reputationInfo", args, true))
	if gameconfig.Number(rejoined["cityList"].([]any)[0].(map[string]any)["num"]) != 0 {
		t.Fatal("rejoining retroactively earned absent income")
	}
	call(b2, "getSendPlotReward", map[string]any{"activityId": 812, "id": "2"}, false)
	if p := os.Getenv("SHIGUANG_SIX_CAMP_HOME_FIXTURE"); p != "" {
		raw, er := json.Marshal(map[string]any{"plot": state, "fame": fame, "records": record, "sent": sent})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
	for _, item := range []int64{110100, 110101} {
		_, err = store.Transaction(account, makers[account], func(r *storage.Role) error { return e.Grant(r, gameplay.NewAward(), item, 1) })
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range windows {
			write(c, map[string]any{"": int64(2000 + i), "mod": "sixCamp", "op": "sendPlot", "data": map[string]any{"activityId": 812, "plotId": item, "sendNum": 1}})
		}
		// Windows belong to peer, so the actor's single real book cannot be spent by them.
		for i, c := range windows {
			if response(c, int64(2000+i))["code"] == nil {
				t.Fatal("cross-role item spend")
			}
		}
		own := []*websocket.Conn{}
		for i := 0; i < 12; i++ {
			c := connect(account)
			defer c.Close()
			own = append(own, c)
			write(c, map[string]any{"": int64(3000 + i), "mod": "sixCamp", "op": "sendPlot", "data": map[string]any{"activityId": 812, "plotId": item, "sendNum": 1}})
		}
		successes := 0
		for i, c := range own {
			if response(c, int64(3000+i))["code"] == nil {
				successes++
			}
		}
		if successes != 1 {
			t.Fatal("book spent repeatedly", item, successes)
		}
		call(a, "sendPlot", map[string]any{"activityId": 812, "plotId": item, "sendNum": 1}, false)
	}
	detail := data(call(a, "sendPlotRecord", args, true))
	list := detail["sendPlotRecordList"].([]any)[0].(map[string]any)["recordList"].([]any)
	if len(list) != 3 || gameconfig.Number(list[0].(map[string]any)["itemNum"]) != 101 || gameconfig.Number(list[1].(map[string]any)["itemNum"]) != 1 || gameconfig.Number(list[2].(map[string]any)["itemNum"]) != 1 {
		t.Fatal("incorrect three-column record", detail)
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_DETAIL_FIXTURE"); p != "" {
		raw, er := json.Marshal(detail)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
