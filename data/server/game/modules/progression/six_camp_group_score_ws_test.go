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

func TestSixCampScoreWebSockets(t *testing.T) {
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
	m.registerSixCampRecord(reg, world)
	m.registerSixCampUI(reg, world)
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
	beforeGroup := call(a, "getGroupList", entry, true)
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
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if er := e.SixCampGroupClock(rs[world], rs[account], []*storage.Role{rs[account], rs[peer]}); er != nil {
			return er
		}
		return fmt.Errorf("abort real group score settlement")
	})
	if err == nil {
		t.Fatal("score settlement rollback missing")
	}
	group := func(v map[string]any) map[string]any {
		return v["data"].(map[string]any)["groupInfoList"].([]any)[0].(map[string]any)
	}
	if gameconfig.Number(group(beforeGroup)["cityScore"]) != 100 || gameconfig.Number(group(beforeGroup)["memberScore"]) != 0 {
		t.Fatal("initial actual territory should be one city")
	}
	latest := call(b, "getGroupList", entry, true)
	row := group(latest)
	if gameconfig.Number(row["cityScore"]) != 200 || gameconfig.Number(row["memberScore"]) != 2 || gameconfig.Number(row["rank"]) != 1 {
		t.Fatal("group query did not settle actual capture and scores", row)
	}
	own := call(a, "getGroupScoreList", map[string]any{"activityId": 812, "unionId": 71}, true)
	scores := own["data"].(map[string]any)["groupScoreInfoList"].([]any)[0].(map[string]any)
	if gameconfig.Number(scores["score"]) != 200 || gameconfig.Number(scores["rank"]) != 1 {
		t.Fatal("rank projections disagree", scores)
	}
	windows := []*websocket.Conn{}
	for i := 0; i < 12; i++ {
		c := connect(account)
		windows = append(windows, c)
		defer c.Close()
	}
	for i, c := range windows {
		write(c, map[string]any{"": int64(1000 + i), "mod": "sixCamp", "op": "getGroupList", "data": entry})
	}
	for i, c := range windows {
		v := response(c, int64(1000+i))
		if v["code"] != nil || gameconfig.Number(group(v)["cityScore"]) != 200 || gameconfig.Number(group(v)["memberScore"]) != 2 {
			t.Fatal("concurrent rank query duplicated capture", v)
		}
	}
	b.Close()
	b2 := connect(peer)
	defer b2.Close()
	latest = call(b2, "getGroupList", entry, true)
	if gameconfig.Number(group(latest)["memberScore"]) != 2 {
		t.Fatal("reconnect lost actual member score")
	}
	if p := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); p != "" {
		other, er := storage.OpenConfig(p)
		if er != nil {
			t.Fatal(er)
		}
		defer other.Close()
		errs := make(chan error, 12)
		for i := 0; i < 12; i++ {
			go func(i int) {
				st := store
				if i%2 == 1 {
					st = other
				}
				_, er := st.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if er := e.SixCampGroupClock(rs[world], rs[account], []*storage.Role{rs[account], rs[peer]}); er != nil {
						return er
					}
					metrics, er := e.SixCampGroupMetrics(rs[world], 1)
					if er != nil {
						return er
					}
					score, er := e.SixCampGroupMemberScore(rs[world], rs, 71)
					if er != nil {
						return er
					}
					if metrics[71].Force != 200 || score != 2 {
						return fmt.Errorf("persisted score mismatch %v %d", metrics, score)
					}
					return nil
				})
				errs <- er
			}(i)
		}
		for i := 0; i < 12; i++ {
			if er := <-errs; er != nil {
				t.Fatal(er)
			}
		}
	}
	if p := os.Getenv("SHIGUANG_SIX_CAMP_SCORE_FIXTURE"); p != "" {
		current, er := store.LoadOrCreate(account, makers[account])
		if er != nil {
			t.Fatal(er)
		}
		snapshot, er := current.Snapshot()
		if er != nil {
			t.Fatal(er)
		}
		detail, er := e.SixCampDetail(current, 812)
		if er != nil {
			t.Fatal(er)
		}
		raw, er := json.Marshal(map[string]any{"group": latest["data"], "rank": own["data"], "actor": snapshot, "detail": detail})
		if er != nil {
			t.Fatal(er)
		}
		if er = os.WriteFile(p, raw, 0600); er != nil {
			t.Fatal(er)
		}
	}
}
