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

func TestSixCampPeakMainWebSockets(t *testing.T) {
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
	world := fmt.Sprintf("peak-detail-ws-%d-world", stamp)
	accounts := []string{fmt.Sprintf("peak-detail-ws-%d-one", stamp), fmt.Sprintf("peak-detail-ws-%d-two", stamp)}
	ids := map[string]int64{accounts[0]: stamp / 1000, accounts[1]: stamp/1000 + 1}
	init := func(acc string) *storage.Role {
		r := user.Initial(acc)
		r.ID = ids[acc]
		r.Set(gameplay.Key(2004, 1034), 1)
		r.Set(1061, 1)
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
			u.Guilds[71].Members[ids[a]] = gameplay.UnionMember{ID: ids[a], Account: a}
		}
		raw, er := json.Marshal(u)
		rs[world].Data = map[string]json.RawMessage{"unions": raw}
		return er
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC)
	ctx := &message.Context{Store: store, Engine: &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}, Initialize: init}
	reg := message.NewRegistry()
	m := &Module{Context: ctx}
	m.registerSixCampPeakBootstrap(reg, world)
	m.registerSixCampBase(reg, world)
	activityReg := message.NewRegistry()
	m.registerActivities(activityReg)
	reg.Register("activity", "getUnionRechargeNameList", activityReg.Dispatch)
	reg.Register("activity", "detail", activityReg.Dispatch)
	reg.Register("activity", "getGroupInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		if !sixCampPeakActivityGroupRequest(q.Data) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid peak group")}, nil
		}
		return m.sixCampPeakActivityGroup(s, q, world)
	})
	reg.Register("user", "login", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, _ := message.Object(q.Data)
		a, _ := obj["token"].(string)
		if ids[a] == 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "unknown test account")}, nil
		}
		s.Account = a
		s.RoleID = ids[a]
		s.Authenticated = true
		r, err := store.LoadOrCreate(a, makers[a])
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"id": ids[a], "activityMainConfigList": ctx.Engine.ActivityMain(r)}}}, nil
	})
	gw := &gateway.Gateway{Registry: reg}
	var handlers sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		gw.ServeHTTP(w, r)
	}))
	defer func() { srv.Close(); handlers.Wait() }()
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
				decoder := msgpack.NewDecoder(bytes.NewReader(raw))
				decoder.SetMapDecoder(func(d *msgpack.Decoder) (any, error) {
					n, err := d.DecodeMapLen()
					if err != nil {
						return nil, err
					}
					m := map[string]any{}
					for j := 0; j < n; j++ {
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
				if er = decoder.Decode(&out); er != nil {
					return nil, er
				}
				n, _ := message.Integer(out[""])
				if n != seq {
					continue
				}
				if (out["code"] == nil) != want {
					return nil, fmt.Errorf("unexpected response %s %v", op, out)
				}
				return out, nil
			}
		}
		login, er := call("user", "login", map[string]any{"token": account}, true)
		if er != nil {
			return er
		}
		if _, er = call("sixCamp", "getPeakCampJoinList", map[string]any{"activityId": 812}, false); er != nil {
			return er
		}
		join, er := call("sixCamp", "getPeakCampJoinList", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		list := join["data"].(map[string]any)["candidateList"].([]any)
		if len(list) != 1 {
			return fmt.Errorf("fake roster %v", join)
		}
		base, er := call("sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		n, _ := message.Integer(base["data"].(map[string]any)["selfRank"])
		if n != 1 || gameconfig.Number(base["data"].(map[string]any)["floor"]) != 10000 || gameconfig.Number(base["data"].(map[string]any)["group"]) != 1 {
			return fmt.Errorf("missing rank %v", base)
		}
		history, er := call("sixCamp", "getImperialRecord", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		if len(history["data"].(map[string]any)["records"].([]any)) != 0 {
			return fmt.Errorf("invented emperor %v", history)
		}
		group, er := call("activity", "getGroupInfo", int64(815), true)
		if er != nil {
			return er
		}
		if len(group["data"].(map[string]any)["joinMemberList"].([]any)) != 2 {
			return fmt.Errorf("missing actual group %v", group)
		}
		detail, er := call("activity", "detail", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		help, er := call("activity", "getUnionRechargeNameList", map[string]any{"activityId": 815}, true)
		if er != nil {
			return er
		}
		if capture {
			entered, er := call("sixCamp", "enter", map[string]any{"activityId": 815, "floorId": base["data"].(map[string]any)["floor"], "groupId": base["data"].(map[string]any)["group"]}, true)
			if er != nil {
				return er
			}
			if len(entered["data"].(map[string]any)["tileInfoList"].([]any)) == 0 {
				return fmt.Errorf("empty peak map")
			}
			landing, er := call("sixCamp", "playerBaseData", map[string]any{"activityId": 815}, true)
			if er != nil {
				return er
			}
			tops := landing["data"].(map[string]any)["top3Union"].([]any)
			if len(tops) != 1 || tops[0].(map[string]any)["name"] != "Actual WS" {
				return fmt.Errorf("actual landing top missing %v", landing)
			}
			if path := os.Getenv("SIX_PEAK_MAIN_WS_FIXTURE"); path != "" {
				raw, marshalErr := json.Marshal(map[string]any{"landing": landing["data"], "login": login["data"], "help": help["data"], "join": join["data"], "base": base["data"], "history": history["data"], "group": group["data"], "detail": detail["data"].(map[string]any)["activity"]})
				if marshalErr != nil {
					return marshalErr
				}
				if er = os.WriteFile(path, raw, 0600); er != nil {
					return er
				}
			}
		}
		if _, er = call("sixCamp", "getImperialRecord", map[string]any{"activityId": 815, "unionId": 71}, false); er != nil {
			return er
		}
		_, er = call("sixCamp", "getPeakCampJoinList", map[string]any{"activityId": 815}, true)
		return er
	}
	var workers sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		workers.Add(1)
		go func(i int) { defer workers.Done(); errs <- run(accounts[i%2], false) }(i)
	}
	workers.Wait()
	close(errs)
	for er := range errs {
		if er != nil {
			t.Fatal(er)
		}
	}
	if err = run(accounts[0], true); err != nil {
		t.Fatal(err)
	}
}
