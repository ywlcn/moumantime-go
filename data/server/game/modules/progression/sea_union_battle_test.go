package progression

import (
	"encoding/base64"
	"encoding/json"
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

func TestSeaUnionBattleOriginalWireAndRecord(t *testing.T) {
	cfg, err := gameconfig.Load("../../../pkg/gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	e := &gameplay.Engine{Config: cfg, Now: func() time.Time { return now }}
	initial := func(account string) *storage.Role {
		r := user.Initial(account)
		r.Set(5001, 1751)
		r.Set(gameplay.Key(1022, 102001), 1)
		r.Set(gameplay.Key(1024, 1), 102001)
		r.Set(3061, now.Unix()-366*86400)
		r.Set(gameplay.Key(2004, 6141), 1)
		r.Set(gameplay.Key(13005, 171001), 100)
		return r
	}
	captain, err := store.LoadOrCreate("sea-union-wire-c", func() *storage.Role { return initial("sea-union-wire-c") })
	if err != nil {
		t.Fatal(err)
	}
	donor, err := store.LoadOrCreate("sea-union-wire-d", func() *storage.Role { return initial("sea-union-wire-d") })
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := store.LoadOrCreate("sea-union-battle-attacker", func() *storage.Role { return initial("sea-union-battle-attacker") })
	if err != nil {
		t.Fatal(err)
	}
	g := &gameplay.UnionData{ID: 55, Level: 6, Leader: captain.ID, Members: map[int64]gameplay.UnionMember{captain.ID: {ID: captain.ID, Account: captain.Account, Joined: now.Unix() - 172800}, donor.ID: {ID: donor.ID, Account: donor.Account, Joined: now.Unix() - 172800}}}
	for id := int64(10); id < 28; id++ {
		g.Members[id] = gameplay.UnionMember{ID: id, Account: "fixture-other", Joined: now.Unix() - 172800}
	}
	raw, _ := json.Marshal(&gameplay.UnionRegistry{NextID: 56, Guilds: map[int64]*gameplay.UnionData{55: g}})
	_, err = store.Transaction(unionAccount, unionInitial, func(r *storage.Role) error {
		if r.Data == nil {
			r.Data = map[string]json.RawMessage{}
		}
		r.Data["unions"] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &message.Context{Store: store, Engine: e, Initialize: initial}
	reg := message.NewRegistry()
	(&Module{Context: ctx}).RegisterHandlers(reg)
	sessions := map[string]*message.Session{captain.Account: {Account: captain.Account, RoleID: captain.ID, Authenticated: true}, donor.Account: {Account: donor.Account, RoleID: donor.ID, Authenticated: true}}
	peers := map[string]*message.Session{captain.Account: {Account: captain.Account, RoleID: captain.ID, Authenticated: true}, donor.Account: {Account: donor.Account, RoleID: donor.ID, Authenticated: true}}
	sessions[attacker.Account] = &message.Session{Account: attacker.Account, RoleID: attacker.ID, Authenticated: true}
	peers[attacker.Account] = &message.Session{Account: attacker.Account, RoleID: attacker.ID, Authenticated: true}
	events := []any{}
	call := func(account, op string, data any) any {
		t.Helper()
		result, err := reg.Dispatch(sessions[account], proto.Request{Sequence: 99, Module: "seaTrade", Operation: op, Data: data})
		if err != nil || result.Response.Code != nil {
			t.Fatal(op, err, result.Response)
		}
		response, err := msgpack.Marshal(result.Response)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := ctx.PollChanges(peers[account])
		if err != nil {
			t.Fatal(err)
		}
		peer, _ := msgpack.Marshal(map[string]any{"changed": changed})
		events = append(events, map[string]any{"operation": op, "request": data, "actor": account, "response": base64.StdEncoding.EncodeToString(response), "peer": base64.StdEncoding.EncodeToString(peer)})
		return result.Response.Data
	}
	data := call(captain.Account, "getUnionShipInfo", nil).(map[string]any)
	uuid := data["uuid"].(string)
	call(captain.Account, "appointCaptain", map[string]any{"targetPlayerId": captain.ID})
	call(donor.Account, "getUnionShipInfo", nil)
	call(donor.Account, "apply", map[string]any{"uuid": uuid, "slotId": int64(2), "donateCount": int64(1)})
	call(donor.Account, "donate", map[string]any{"uuid": uuid, "itemId": int64(171001), "count": int64(2)})
	call(captain.Account, "getDonation", map[string]any{"uuid": uuid})
	call(captain.Account, "getDonation", map[string]any{"uuid": uuid})
	now = now.Add(4 * time.Hour)
	matches := call(attacker.Account, "getMatchList", nil).(map[string]any)
	if len(matches["unionList"].([]map[string]any)) != 1 {
		t.Fatal("real fleet missing")
	}
	call(attacker.Account, "shipRecord", map[string]any{"uuid": uuid})
	call(attacker.Account, "fight", map[string]any{"uuid": uuid, "unionId": int64(55), "targetPlayerId": captain.ID, "teamType": int64(9), "revengeBattleTime": int64(0)})
	record := call(donor.Account, "getUnionBattleRecord", nil).(map[string]any)
	if len(record["battleList"].([]gameplay.SeaBattle)) != 1 {
		t.Fatal("actual battle missing")
	}
	now = now.Add(6 * time.Hour)
	call(donor.Account, "getUnionShipInfo", nil)
	call(donor.Account, "getUnionReward", map[string]any{"uuid": uuid, "slotId": int64(2)})
	call(donor.Account, "getUnionReward", map[string]any{"uuid": uuid, "slotId": int64(2)})
	call(donor.Account, "getUnionTradeRecord", nil)
	if path := os.Getenv("SHIGUANG_SEA_UNION_BATTLE_WIRE_OUTPUT"); path != "" {
		raw, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
