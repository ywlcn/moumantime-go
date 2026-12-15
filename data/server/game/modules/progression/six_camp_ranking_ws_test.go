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

func TestSixCampRankingWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("six-ranking-ws-%d", time.Now().UnixNano())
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
	m.registerSixCampRoster(reg, world)
	m.registerSixCampRanking(reg, world)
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
	server := httptest.NewServer(&gateway.Gateway{Registry: reg})
	defer server.Close()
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
	call(a, "syncPower", args, true)
	now = now.Add(10 * time.Minute)
	call(a, "summon", map[string]any{"activityId": 812, "summonList": []any{map[string]any{"soldierType": 1, "count": 10}}}, true)
	actor, err := store.LoadOrCreate(account, makers[account])
	if err != nil {
		t.Fatal(err)
	}
	home := gameplay.Get(actor, gameplay.Key(44147, 1))
	var route []int64
	queue := [][]int64{{home}}
	seen := map[int64]bool{home: true}
	for len(queue) > 0 && route == nil {
		path := queue[0]
		queue = queue[1:]
		from := cfg.Get("SixCampTile", path[len(path)-1])
		for _, tile := range cfg.Tables["SixCampTile"] {
			tid := tile.N("tid")
			dx, dy := tile.N("x")-from.N("x"), tile.N("y")-from.N("y")
			near := (dy == 0 && (dx == 1 || dx == -1)) || ((dy == 1 || dy == -1) && (dx == 0 || (from.N("y")%2 == 0 && dx == -1) || (from.N("y")%2 != 0 && dx == 1)))
			if tile.N("mapType") != 1 || seen[tid] || !near {
				continue
			}
			next := append(append([]int64{}, path...), tid)
			if gameplay.Get(actor, gameplay.Key(38147, tid)) == gameplay.Get(actor, 26147) {
				seen[tid] = true
				queue = append(queue, next)
			} else if tile.N("city") == 0 && len(tile.A("npc_mod")) > 0 {
				route = next
				break
			}
		}
	}
	if route == nil {
		t.Fatal("no real target")
	}
	raw := []any{}
	for _, id := range route {
		raw = append(raw, id)
	}
	call(a, "move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": raw, "homePathList": raw}, true)
	now = now.Add(time.Hour)
	call(a, "ping", entry, true)
	rankArgs := map[string]any{"activityId": 812, "unionId": 71}
	for _, socket := range []*websocket.Conn{a, b} {
		r := call(socket, "getMemberScoreRank", rankArgs, true)
		list := r["data"].(map[string]any)["infoList"].([]any)
		if len(list) != 2 || gameconfig.Number(list[0].(map[string]any)["score"]) != 2 {
			t.Fatal("wire battle rank incorrect", r)
		}
		call(socket, "memberScoreList", rankArgs, true)
		territory := call(socket, "getUnionTile", rankArgs, true)
		if len(territory["data"].(map[string]any)["tileIds"].([]any)) < 2 {
			t.Fatal("wire real capture missing")
		}
		call(socket, "getFloorUnionNum", args, true)
	}

	sockets := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		acc := account
		if i%2 == 1 {
			acc = peer
		}
		c := connect(acc)
		defer c.Close()
		sockets = append(sockets, c)
		write(c, map[string]any{"": int64(700 + i), "mod": "sixCamp", "op": "getUnionRank", "data": rankArgs})
	}
	wires := map[string]any{}
	for i, c := range sockets {
		r := response(c, int64(700+i))
		if r["code"] != nil {
			t.Fatal(r)
		}
		rows := r["data"].(map[string]any)["infoList"].([]any)
		row := gameconfig.Row(rows[0].(map[string]any))
		if len(rows) != 1 || row.N("memberBattleScore") != 2 || row.N("rank") != 1 || row.N("cityScore") <= 100 {
			t.Fatal("wire actual rank", r)
		}
		if i == 0 {
			raw, er := msgpack.Marshal(r)
			if er != nil {
				t.Fatal(er)
			}
			wires["rank"] = base64.StdEncoding.EncodeToString(raw)
		}
	}
	latest, er := store.LoadOrCreate(account, makers[account])
	if er != nil {
		t.Fatal(er)
	}
	detail, er := e.SixCampDetail(latest, 812)
	if er != nil {
		t.Fatal(er)
	}
	wires["detail"] = detail
	if out := os.Getenv("SIX_RANK_WIRE_OUT"); out != "" {
		raw, er := json.Marshal(wires)
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(out, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}

	personal := call(a, "getSelfReport", args, true)
	if len(personal["data"].(map[string]any)["reportList"].([]any)) == 0 {
		t.Fatal("missing personal combat report")
	}
	other := call(b, "getSelfReport", args, true)
	if len(other["data"].(map[string]any)["reportList"].([]any)) != 0 {
		t.Fatal("cross-account report leak")
	}
	call(a, "getCityReport", args, true)
	call(a, "backHome", args, false)
	rev := []any{}
	for i := len(route) - 1; i >= 0; i-- {
		rev = append(rev, route[i])
	}
	call(a, "move", map[string]any{"activityId": 812, "soldierType": 1, "pathList": rev, "homePathList": []any{home}}, true)
	now = now.Add(time.Hour)
	call(a, "ping", entry, true)
	call(a, "backHome", args, false)
	a.Close()
	reconnected := connect(account)
	defer reconnected.Close()
	re := call(reconnected, "enter", entry, true)
	if re["data"].(map[string]any)["backHome"] != false {
		t.Fatal("relogin advertised unification")
	}
	call(reconnected, "getUnionRank", rankArgs, true)
	call(reconnected, "getUnionRank", map[string]any{"activityId": 812, "unionId": 999}, false)
	call(reconnected, "backHome", args, false)
}
