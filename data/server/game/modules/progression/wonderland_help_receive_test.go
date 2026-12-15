package progression

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWonderlandHelpReceiveWebSockets(t *testing.T) {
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
	prefix := fmt.Sprintf("wonder-receive-ws-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	initial := map[string]func() *storage.Role{account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, r := range roles {
			r.Set(gameplay.Key(2004, 6160), true)
			r.Set(1061, 1)
			r.Set(gameplay.Key(13005, 170120), 100)
			r.Set(gameplay.Key(13005, 101000), 0)
			r.Set(1061, 1)
			r.Set(gameplay.Key(2004, 116), 1)
			r.Set(5015, 1)
			r.Set(gameplay.Key(1022, 102001), 1)
			r.Set(gameplay.Key(2022, 102001), 1)
			r.Set(gameplay.Key(1024, 1), 102001)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerWonderlandFoundation(reg, world)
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
	defer server.Close()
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
	pushes := []map[string]any{}
	response := func(c *websocket.Conn, seq int64) map[string]any {
		t.Helper()
		for {
			v := read(c)
			n, _ := message.Integer(v[""])
			if n == -3 {
				pushes = append(pushes, v)
			}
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
	call := func(c *websocket.Conn, op string, data any, want bool) map[string]any {
		t.Helper()
		seq++
		mod := "wonderland"
		if op == "recoverItem" {
			mod = "item"
		}
		write(c, map[string]any{"": seq, "mod": mod, "op": op, "data": data})
		v := response(c, seq)
		if (v["code"] == nil) != want {
			t.Fatalf("%s %+v", op, v)
		}
		if want {
			raw, err := msgpack.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(raw)
		}
		return v
	}

	call(a, "enterActivity", map[string]any{"activityId": 818}, false)
	call(a, "leaveActivity", nil, false)
	call(a, "enterActivity", map[string]any{"activityId": 819}, true)
	wires["enter.first"] = wires["enterActivity"]
	move := func(island, x, y int64) map[string]any {
		return map[string]any{"activityId": 819, "isLandId": island, "position": map[string]any{"x": x, "y": y}}
	}

	call(a, "move", move(1, 25, 15), true)
	explore := func(x, y int64) map[string]any {
		return map[string]any{"activityId": 819, "position": map[string]any{"x": x, "y": y}, "eventId": nil, "autoFlag": nil}
	}
	call(a, "explore", explore(0, 0), false)
	call(a, "explore", explore(25, 14), true)
	wires["explore.first"] = wires["explore"]
	call(a, "explore", explore(25, 14), false)
	call(a, "move", move(1, 25, 14), true)
	call(a, "explore", explore(24, 14), true)

	call(a, "explore", explore(26, 14), true)
	wires["guardian.discover"] = wires["explore"]
	call(a, "helpLogList", map[string]any{"activityId": 819}, true)
	wires["log.alive"] = wires["helpLogList"]
	call(b, "helpLogList", map[string]any{"activityId": 819}, false)
	enter := map[string]any{"activityId": 819, "type": 1, "islandId": 1, "bossId": 0, "position": map[string]any{"x": 26, "y": 14}}
	call(a, "battleFieldEnter", enter, true)
	attack := map[string]any{"activityId": 819, "type": 1, "targetUserId": 6, "unionUserId": []any{}, "autoFlag": false}
	call(a, "battleFieldOperate", attack, true)
	wires["attack.first"] = wires["battleFieldOperate"]
	call(a, "battleFieldOperate", attack, false)
	now = now.Add(time.Second)
	call(a, "battleFieldOperate", attack, true)
	now = now.Add(time.Second)
	call(a, "battleFieldOperate", attack, true)
	wires["attack.kill"] = wires["battleFieldOperate"]
	call(a, "helpLogList", map[string]any{"activityId": 819}, true)
	wires["log.dead"] = wires["helpLogList"]
	request := map[string]any{"activityId": 819, "islandId": 1, "position": map[string]any{"x": 26, "y": 14}}
	// A foreign finder, malformed request and empty batch refuse without closing the connection.
	call(b, "enterActivity", map[string]any{"activityId": 819}, true)
	call(b, "helpLogReceive", request, false)
	call(b, "getUserData", map[string]any{"activityId": 819}, true)
	call(a, "helpLogReceive", map[string]any{"activityId": 819, "islandId": 1, "position": map[string]any{"x": 0, "y": 0}}, false)
	call(a, "getUserData", map[string]any{"activityId": 819}, true)
	call(a, "helpLogReceive", request, true)
	wires["single"] = wires["helpLogReceive"]
	call(a, "helpLogList", map[string]any{"activityId": 819}, true)
	wires["log.claimed"] = wires["helpLogList"]
	// Clear the remaining authored guardians and exercise the original pre-transition batch.
	_, err = store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }}, func(rs map[string]*storage.Role) error {
		return wonderClearRemainingFloorWS(e, rs[world], rs[account], func() { now = now.Add(time.Second) })
	})
	if err != nil {
		t.Fatal(err)
	}
	call(a, "helpLogList", map[string]any{"activityId": 819}, true)
	wires["log.batch"] = wires["helpLogList"]
	call(a, "enterFloor", map[string]any{"activityId": 819}, false)
	call(a, "helpLogReceiveAll", map[string]any{"activityId": 819}, true)
	wires["batch"] = wires["helpLogReceiveAll"]
	empty := call(a, "helpLogReceiveAll", map[string]any{"activityId": 819}, false)
	raw, _ := msgpack.Marshal(empty)
	wires["empty"] = base64.StdEncoding.EncodeToString(raw)
	denied := call(a, "helpLogReceive", request, false)
	raw, _ = msgpack.Marshal(denied)
	wires["denied"] = base64.StdEncoding.EncodeToString(raw)
	call(a, "helpLogList", map[string]any{"activityId": 819}, true)
	wires["log.empty"] = wires["helpLogList"]
	call(a, "enterFloor", map[string]any{"activityId": 819}, true)
	call(a, "helpLogReceive", request, false)
	c := connect(account)
	defer c.Close()
	call(c, "getUserData", map[string]any{"activityId": 819}, true)
	wires["reopen"] = wires["getUserData"]
	if out := os.Getenv("WONDER_RECEIVE_WIRE_OUT"); out != "" {
		raw, _ := json.Marshal(wires)
		if err = os.WriteFile(out, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func wonderClearRemainingFloorWS(e *gameplay.Engine, world, actor *storage.Role, tick func()) error {
	out, err := e.WonderlandFoundation(world, actor, "getUserData", 819)
	if err != nil {
		return err
	}
	floor := out.(map[string]any)["floor"].(gameplay.WonderlandFloor)
	for _, island := range floor.Islands {
		if island.Keys > 0 {
			continue
		}
		tiles := map[gameplay.WonderlandPosition]int64{}
		entry := gameplay.WonderlandPosition{}
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") != 251 || r.N("id") != island.ID {
				continue
			}
			raw, _ := r["mapParam"].(string)
			for _, v := range strings.Split(raw, "|") {
				bits := strings.Split(v, "=")
				xy := strings.Split(bits[0], ",")
				x, _ := strconv.ParseInt(xy[0], 10, 64)
				y, _ := strconv.ParseInt(xy[1], 10, 64)
				k, _ := strconv.ParseInt(bits[1], 10, 64)
				tiles[gameplay.WonderlandPosition{X: x, Y: y}] = k
				if k == 4 {
					entry = gameplay.WonderlandPosition{X: x, Y: y}
				}
			}
		}
		if _, err = e.WonderlandMove(world, actor, 819, island.ID, entry); err != nil {
			return err
		}
		opened := map[gameplay.WonderlandPosition]bool{}
		current := entry
		var target gameplay.WonderlandPosition
		for n := 0; n < 3; n++ {
			queue := []gameplay.WonderlandPosition{current}
			seen := map[gameplay.WonderlandPosition]bool{current: true}
			found := false
			var stand gameplay.WonderlandPosition
			for len(queue) > 0 && !found {
				p := queue[0]
				queue = queue[1:]
				for _, d := range []gameplay.WonderlandPosition{{X: 1, Y: 0}, {X: -1, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: -1}} {
					q := gameplay.WonderlandPosition{X: p.X + d.X, Y: p.Y + d.Y}
					if tiles[q] == 3 && !opened[q] {
						stand, target, found = p, q, true
						break
					}
					if !seen[q] && (tiles[q] == 4 || opened[q]) {
						seen[q] = true
						queue = append(queue, q)
					}
				}
			}
			if !found {
				return errors.New("test cannot find frontier")
			}
			if _, err = e.WonderlandMove(world, actor, 819, island.ID, stand); err != nil {
				return err
			}
			current = stand
			if _, _, _, err = e.WonderlandExplore(world, actor, 819, target); err != nil {
				return err
			}
			opened[target] = true
		}
		if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldEnter", 819, 1, island.ID, 0, target); err != nil {
			return err
		}
		monster := int64(0)
		for _, r := range e.Config.Tables["WonderlandIsland"] {
			if r.N("activity_type") == 251 && r.N("id") == island.ID {
				monster = 5 + r.N("mapType")
			}
		}
		for n := 0; n < 3; n++ {
			tick()
			if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldOperate", 819, 1, 0, monster, gameplay.WonderlandPosition{}); err != nil {
				return err
			}
		}
		if _, _, err = e.WonderlandGuardian(world, actor, "battleFieldLeave", 819, 0, 0, 0, gameplay.WonderlandPosition{}); err != nil {
			return err
		}
	}
	return nil
}
