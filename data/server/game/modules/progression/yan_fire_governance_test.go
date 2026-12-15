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

func TestYanFireGovernanceWire(t *testing.T) {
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
	prefix := fmt.Sprintf("yan-governance-wire-%d", time.Now().UnixNano())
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
	m.registerYanFireGovernanceWorld(reg, world)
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

	camp := map[string]any{"activityId": 813, "campId": 1}
	call(session, "getAllCampPlayerInfo", camp, true)
	call(session, "getCampUnionList", camp, true)
	call(session, "getAllCampPlayerInfo", map[string]any{"activityId": 813, "campId": 2}, false)
	appoint := map[string]any{"activityId": 813, "commanderList": []any{session.RoleID, peerSession.RoleID}}
	call(peerSession, "setCommander", appoint, false)
	call(session, "setCommander", appoint, true)
	changed, err := ctx.PollChanges(peerSession)
	if err != nil || len(changed) == 0 {
		t.Fatal("commander update did not notify actual peer", err)
	}
	stored, err := store.LoadOrCreate(peer, initial[peer])
	if err != nil || gameplay.Get(stored, gameplay.Key(18195, peerSession.RoleID)) != 1 {
		t.Fatal("peer command projection stale", err)
	}
	mark := func(text string) map[string]any {
		return map[string]any{"activityId": 813, "tileTid": 1069, "text": text}
	}
	firstMark := call(session, "signTile", mark("rally"), true)
	encodedMark, err := msgpack.Marshal(firstMark.Response)
	if err != nil {
		t.Fatal(err)
	}
	wires["signTile.nonempty"] = base64.StdEncoding.EncodeToString(encodedMark)
	call(peerSession, "signTile", mark("advance"), true)
	call(session, "signTile", mark(""), true)
	notices := ctx.Drain(peerSession)
	found := false
	for _, push := range notices {
		if push.OpCode == 2292007 {
			found = true
			if value, ok := push.Data.(map[string]any); !ok || len(value) != 0 {
				t.Fatal("queued mark resurrected old text")
			}
		}
	}
	if !found {
		t.Fatal("peer missing original 2292007 mark push")
	}
	call(peerSession, "setCityMaster", map[string]any{"activityId": 813, "playerId": peerSession.RoleID, "tileTid": 1069}, false)
	call(session, "setCityMaster", map[string]any{"activityId": 813, "playerId": peerSession.RoleID, "tileTid": 1069}, true)
	call(session, "setCityMaster", map[string]any{"activityId": 813, "playerId": session.RoleID, "tileTid": 1069}, false)
	call(session, "signTile", mark("bad\nmark"), false)
	if path := os.Getenv("YAN_FIRE_GOVERNANCE_WIRE_OUT"); path != "" {
		data, _ := json.Marshal(wires)
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
