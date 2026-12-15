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

func TestYanFireCombatWire(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-combat-wire-%d", time.Now().UnixNano())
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
	m.registerYanFireCombatWorld(reg, world)
	session := &message.Session{Account: account, RoleID: roles[account].ID, Authenticated: true}
	peerSession := &message.Session{Account: peer, RoleID: roles[peer].ID, Authenticated: true}
	wires := map[string]string{}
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
	call(session, "syncPower", 813, true)
	summon := func(n any) any {
		return map[string]any{"activityId": 813, "summonList": []any{map[string]any{"soldierType": 1, "count": n}}}
	}
	call(session, "summon", summon(1.5), false)
	call(session, "summon", summon(10), true)
	path := []any{1075, 1074, 1070}
	move := map[string]any{"activityId": 813, "soldierType": 1, "pathList": path, "homePathList": path}
	call(session, "move", move, true)
	call(session, "summon", summon(1), false)
	now = now.Add(2 * time.Second)
	call(session, "ping", 813, true)
	call(session, "fight", map[string]any{"activityId": 813, "tileTid": 1070}, true)
	call(session, "getTileDetail", map[string]any{"activityId": 813, "tileTid": 1070}, true)
	call(session, "fightSpeedUp", map[string]any{"activityId": 813, "tileTid": 1070, "useCnt": 1}, true)
	now = now.Add(10 * time.Second)
	call(session, "fight", map[string]any{"activityId": 813, "tileTid": 1070}, true)
	call(session, "getSelfReport", 813, true)
	call(session, "getCityReport", 813, true)
	// The recovered pool is a bounded persisted fixture for adapter wiring; its
	// real casualty/healing producer and repeated claim are covered by core tests.
	_, err = store.TransactionMany(initial, func(roles map[string]*storage.Role) error {
		var state gameplay.YanFireBattle
		if err := json.Unmarshal(roles[world].Data["yanFire:battle:v1"], &state); err != nil {
			return err
		}
		state.Combat.Recovered[session.RoleID] = 1
		state.Players[account].Reserve = 0
		raw, err := json.Marshal(&state)
		if err != nil {
			return err
		}
		roles[world].Data["yanFire:battle:v1"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call(session, "woundedSummon", 813, true)
	call(session, "woundedSummon", 813, false)
	call(session, "fightSpeedUp", map[string]any{"activityId": 813, "tileTid": 1070, "useCnt": 1.5}, false)
	if path := os.Getenv("YAN_FIRE_COMBAT_WIRE_OUT"); path != "" {
		b, err := json.Marshal(wires)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
