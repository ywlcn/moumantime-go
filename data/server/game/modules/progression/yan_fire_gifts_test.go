package progression

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/vmihailenco/msgpack/v5"
	"os"
	"shiguang/game/message"
	"shiguang/game/modules/user"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"testing"
	"time"
)

func TestYanFireGiftsWire(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 2, 0, 1, 0, time.UTC)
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
	prefix := fmt.Sprintf("yan-gifts-wire-%d", time.Now().UnixNano())
	world, account, peer := prefix+"-world", prefix+"-actor", prefix+"-peer"
	giant := int64(0)
	for _, row := range cfg.Tables["Giant"] {
		if row.N("soldier_type") == 1 && (giant == 0 || row.N("tid") < giant) {
			giant = row.N("tid")
		}
	}
	initial := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return user.Initial(account) }, peer: func() *storage.Role { return user.Initial(peer) }}
	roles, err := store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		for _, key := range []string{account, peer} {
			r := roles[key]
			r.Set(gameplay.Key(2004, 5038), 1)
			r.Set(gameplay.Key(1022, giant), 1)
			r.Set(gameplay.Key(52099, giant), 10000)
			r.Set(gameplay.Key(13005, 161001), 1)
		}
		r, p := roles[account], roles[peer]
		u, err := gameplay.ReadUnions(roles[world])
		if err != nil {
			return err
		}
		u.Guilds[r.ID] = &gameplay.UnionData{ID: r.ID, Leader: r.ID, Members: map[int64]gameplay.UnionMember{r.ID: {ID: r.ID, Account: account, Job: 1}, p.ID: {ID: p.ID, Account: peer, Job: 4}}}
		b, err := json.Marshal(u)
		if err != nil {
			return err
		}
		if roles[world].Data == nil {
			roles[world].Data = map[string]json.RawMessage{}
		}
		roles[world].Data["unions"] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.registerYanFireBattleWorld(reg, world)
	m.registerYanFireEconomyWorld(reg, world)
	m.registerYanFireGiftsWorld(reg, world)
	session := &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	peerSession := &message.Session{Account: peer, RoleID: roles[peer].ID, Authenticated: true}
	wires := map[string]string{}
	if !yanFireActivityGroupRequest(int64(813)) || !yanFireActivityGroupRequest(map[string]any{"activityId": 813}) || yanFireActivityGroupRequest(int64(812)) {
		t.Fatal("wrong activity group dispatch")
	}
	group, err := m.yanFireActivityGroup(session, proto.Request{Sequence: 37, Data: map[string]any{"activityId": 813}}, world)
	if err != nil || group.Response.Code != nil {
		t.Fatal("weekly group", err)
	}
	data := group.Response.Data.(map[string]any)
	if len(data["unionInfoList"].([]any)) != 1 || len(data["joinMemberList"].([]any)) != 2 || data["myUnionId"] != session.RoleID {
		t.Fatal("group differs from frozen actual roster")
	}
	encoded, err := msgpack.Marshal(group.Response)
	if err != nil {
		t.Fatal(err)
	}
	wires["activity.getGroupInfo"] = base64.StdEncoding.EncodeToString(encoded)
	bad, err := m.yanFireActivityGroup(session, proto.Request{Sequence: 37, Data: map[string]any{"activityId": 813, "unexpected": 1}}, world)
	if err != nil || bad.Response.Code == nil {
		t.Fatal("unknown group fields accepted")
	}

	call := func(s *message.Session, op string, data any, want bool) message.Result {
		t.Helper()
		out, err := reg.Dispatch(s, proto.Request{Sequence: 37, Module: "yanFire", Operation: op, Data: data})
		if err != nil || (out.Response.Code == nil) != want {
			t.Fatalf("%s: %+v %v", op, out, err)
		}
		if want && s == session {
			b, err := msgpack.Marshal(out.Response)
			if err != nil {
				t.Fatal(err)
			}
			wires[op] = base64.StdEncoding.EncodeToString(b)
		}
		return out
	}
	call(session, "ping", 813, false)

	call(session, "enter", 813, true)
	call(peerSession, "enter", 813, true)
	call(session, "reputationInfo", 813, true)
	call(session, "getRedPoint", map[string]any{"activityId": 813}, true)
	call(session, "getRedPoint", 813, false)
	call(session, "getTaskStrategicReward", map[string]any{"activityId": 813, "tileList": []any{1069}}, false)
	now = now.Add(time.Minute)
	call(session, "reputationInfo", 813, true)
	// Independent fixture: ownership is an ordinary battle-produced state. Core
	// integration test above reaches it by real march/combat instead of seeding.
	_, err = store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		var state map[string]any
		if err := json.Unmarshal(roles[world].Data["yanFire:battle:v1"], &state); err != nil {
			return err
		}
		tiles := state["Tiles"].(map[string]any)
		tiles["1069"].(map[string]any)["Camp"] = float64(1)
		encoded, err := json.Marshal(state)
		if err != nil {
			return err
		}
		roles[world].Data["yanFire:battle:v1"] = encoded
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call(session, "getRedPoint", map[string]any{"activityId": 813}, true)
	call(session, "getTaskStrategicReward", map[string]any{"activityId": 813, "tileList": []any{1069}}, true)
	now = now.Add(time.Minute)
	call(session, "reputationInfo", 813, true)
	call(session, "receiveReputationReward", 813, true)
	call(session, "receiveReputationReward", 813, false)

	args := map[string]any{"activityId": 813}
	call(session, "getBoxReward", args, false)
	call(session, "sendPlot", map[string]any{"activityId": 813, "plotId": 161006, "sendNum": 1}, true)
	call(session, "sendPlot", map[string]any{"activityId": 813, "plotId": 161006, "sendNum": 1}, false)
	call(session, "plotInfo", args, true)
	call(session, "sendPlotRecord", args, true)
	call(session, "getSendPlotReward", map[string]any{"activityId": 813, "id": 0}, false)
	call(session, "getSendPlotReward", map[string]any{"activityId": 813, "id": "0"}, true)
	call(peerSession, "getSendPlotReward", map[string]any{"activityId": 813, "id": "0"}, true)
	call(session, "getSendPlotReward", map[string]any{"activityId": 813, "id": "0"}, false)
	call(session, "getBoxReward", args, true)
	call(session, "getBoxReward", args, false)
	if path := os.Getenv("YAN_FIRE_GIFTS_WIRE_OUT"); path != "" {
		data, _ := json.Marshal(wires)
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
