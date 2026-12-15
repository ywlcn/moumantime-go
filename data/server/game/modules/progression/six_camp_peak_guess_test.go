package progression

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"shiguang/game/message"
	"shiguang/gateway"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSixCampPeakGuessWebSockets(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	var store *storage.Store
	if c := os.Getenv("SHIGUANG_STORAGE_TEST_CONFIG"); c != "" {
		store, err = storage.OpenConfig(c)
	} else {
		store, err = storage.New(t.TempDir())
	}
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stamp := time.Now().UnixNano()
	world := fmt.Sprintf("peak-ws-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-ws-%d-one", stamp), fmt.Sprintf("peak-ws-%d-two", stamp), fmt.Sprintf("peak-ws-%d-three", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1, accounts[2]: stamp/1000 + 2}
	init := func(acc string) *storage.Role {
		r := &storage.Role{ID: ids[acc], Account: acc, Attributes: map[string]any{}}
		r.Set(gameplay.Key(2004, 1034), 1)
		r.Set(1061, 120+ids[acc]-stamp/1000)
		r.Set(7001, acc)
		return r
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}}
	for _, acc := range accounts {
		makers[acc] = func() *storage.Role { return init(acc) }
	}
	_, err = store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		u := &gameplay.UnionRegistry{Guilds: map[int64]*gameplay.UnionData{71: {ID: 71, Name: "Actual WS", BuildValue: 10, Leader: ids[accounts[0]], Members: map[int64]gameplay.UnionMember{}}}}
		for _, a := range accounts {
			gid := int64(71)
			for i, x := range accounts {
				if x == a {
					gid += int64(i)
				}
			}
			u.Guilds[gid] = &gameplay.UnionData{ID: gid, Name: a, Leader: ids[a], Members: map[int64]gameplay.UnionMember{ids[a]: {ID: ids[a], Account: a}}}
		}
		raw, er := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 16, 30, 0, 0, time.UTC)
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}, Initialize: init}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampPeakBootstrap(reg, world)
	m.registerSixCampPeakGuess(reg, world)
	m.registerSixCampBase(reg, world)
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		a, _ := obj["token"].(string)
		if ids[a] == 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "unknown test account")}, nil
		}
		s.Account = a
		s.RoleID = ids[a]
		s.Authenticated = true
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": ids[a]}}}, nil
	})
	gw := &gateway.Gateway{Registry: reg}
	var handlers sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer func() { srv.Close(); handlers.Wait() }()
	var wins atomic.Int32
	var rewardPhase bool
	var savedAward any
	var guard sync.Mutex
	run := func(account string, capture bool) error {
		c, _, er := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1), http.Header{"Origin": []string{srv.URL}})
		if er != nil {
			return er
		}
		defer c.Close()
		seq := int64(0)
		call := func(mod, op string, data any, want bool) (map[string]any, error) {
			seq++
			raw, er := msgpack.Marshal(map[string]any{"": seq, "mod": mod, "op": op, "data": data})
			if er != nil {
				return nil, er
			}
			c.SetWriteDeadline(time.Now().Add(15 * time.Second))
			if er = c.WriteMessage(websocket.BinaryMessage, raw); er != nil {
				return nil, er
			}
			c.SetReadDeadline(time.Now().Add(20 * time.Second))
			for {
				_, raw, er = c.ReadMessage()
				if er != nil {
					return nil, er
				}
				out := map[string]any{}
				if er = msgpack.Unmarshal(raw, &out); er != nil {
					return nil, er
				}
				n, _ := message.Integer(out[""])
				if n != seq {
					continue
				}
				if op != "getGuessReward" && (out["code"] == nil) != want {
					return nil, fmt.Errorf("unexpected response %s %v", op, out)
				}
				return out, nil
			}
		}
		if _, er = call("user", "login", map[string]any{"token": account}, true); er != nil {
			return er
		}

		if !rewardPhase {
			if _, er = call("sixCamp", "enter", map[string]any{"activityId": 815, "floorId": 10000, "groupId": 1}, true); er != nil {
				return er
			}
			if _, er = call("sixCamp", "guessSelect", map[string]any{"activityId": 815, "unionIdArr": []any{71, 72, 73}}, true); er != nil {
				return er
			}
			if _, er = call("sixCamp", "guessSelect", map[string]any{"activityId": 815, "unionIdArr": []any{71, 71, 73}}, false); er != nil {
				return er
			}
		} else {
			award, er := call("sixCamp", "getGuessReward", map[string]any{"activityId": 815}, true)
			if er != nil {
				return er
			}
			if award["code"] == nil {
				wins.Add(1)
				guard.Lock()
				savedAward = award["data"]
				guard.Unlock()
			}
		}
		data, er := call("sixCamp", "getGuessData", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		if len(data["data"].(map[string]any)["unionIdArr"].([]any)) != 3 {
			return fmt.Errorf("choice missing")
		}
		if capture {
			detail, er := call("sixCamp", "playerGuessDetail", map[string]any{"activityId": 815, "param": 3}, true)
			if er != nil {
				return er
			}
			for _, raw := range detail["data"].(map[string]any)["playerList"].([]any) {
				row := raw.(map[string]any)
				id, _ := message.Integer(row["playerId"])
				sid, _ := message.Integer(row["serverId"])
				if sid != 120+id-stamp/1000 {
					return fmt.Errorf("wrong real server %d", sid)
				}
			}
			if len(detail["data"].(map[string]any)["playerList"].([]any)) != 3 {
				return fmt.Errorf("fake winners")
			}
			if file := os.Getenv("SIX_PEAK_GUESS_WS_FIXTURE"); file != "" {
				r, er := store.LoadOrCreate(account, makers[account])
				if er != nil {
					return er
				}
				cfg, er := ctx.Engine.SixCampPeakDetail(r)
				if er != nil {
					return er
				}
				raw, _ := json.Marshal(map[string]any{"after": data["data"], "award": savedAward, "detail": detail["data"], "config": cfg})
				if er := os.WriteFile(file, raw, 0600); er != nil {
					return er
				}
			}
		}
		return nil
	}
	// Establish real entrants through their normal WS entry before concurrency.
	for _, a := range accounts {
		if er := run(a, false); er != nil {
			t.Fatal(er)
		}
	}
	var workers sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		workers.Add(1)
		go func(i int) { defer workers.Done(); errs <- run(accounts[i%3], false) }(i)
	}
	workers.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}

	now = now.Add(5*24*time.Hour + time.Hour)
	rewardPhase = true
	var rewards sync.WaitGroup
	for i := 0; i < 12; i++ {
		rewards.Add(1)
		go func(i int) {
			defer rewards.Done()
			if er := run(accounts[i%3], false); er != nil {
				t.Error(er)
			}
		}(i)
	}
	rewards.Wait()
	if wins.Load() != 3 {
		t.Fatal("duplicate reward", wins.Load())
	}
	for _, a := range accounts {
		r, er := store.LoadOrCreate(a, makers[a])
		if er != nil || gameplay.Get(r, gameplay.Key(13005, 101000)) != 3 {
			t.Fatal("persisted reward", er)
		}
	}
	if err = run(accounts[0], true); err != nil {
		t.Fatal(err)
	}
}
