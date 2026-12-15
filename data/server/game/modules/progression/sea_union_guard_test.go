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

func TestSeaUnionGuardOriginalWireAndQueues(t *testing.T) {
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
		pushes := map[string]string{}
		peerPushes := map[string]string{}
		for account, session := range sessions {
			raw, er := msgpack.Marshal(ctx.Drain(session))
			if er != nil {
				t.Fatal(er)
			}
			pushes[account] = base64.StdEncoding.EncodeToString(raw)
			raw, er = msgpack.Marshal(ctx.Drain(peers[account]))
			if er != nil {
				t.Fatal(er)
			}
			peerPushes[account] = base64.StdEncoding.EncodeToString(raw)
			var left, right any
			lb, _ := base64.StdEncoding.DecodeString(pushes[account])
			rb, _ := base64.StdEncoding.DecodeString(peerPushes[account])
			msgpack.Unmarshal(lb, &left)
			msgpack.Unmarshal(rb, &right)
			lj, _ := json.Marshal(left)
			rj, _ := json.Marshal(right)
			if string(lj) != string(rj) {
				t.Fatal("window queues diverged")
			}
		}
		events = append(events, map[string]any{"pushes": pushes, "peerPushes": peerPushes, "operation": op, "request": data, "actor": account, "response": base64.StdEncoding.EncodeToString(response), "peer": base64.StdEncoding.EncodeToString(peer)})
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
	call(captain.Account, "getGuard", map[string]any{"uuid": uuid})
	call(captain.Account, "setFellowReward", map[string]any{"uuid": uuid, "slotIds": []any{int64(2), int64(3)}})
	call(captain.Account, "inviteGuard", map[string]any{"uuid": uuid, "targetPlayerId": donor.ID, "fellowType": int64(0)})
	call(donor.Account, "refuseGuard", map[string]any{"uuid": uuid})
	call(captain.Account, "inviteGuard", map[string]any{"uuid": uuid, "targetPlayerId": donor.ID, "fellowType": int64(1)})
	call(captain.Account, "cancelInviteGuard", map[string]any{"uuid": uuid})
	call(captain.Account, "appointGuard", map[string]any{"uuid": uuid, "targetPlayerId": donor.ID})
	call(donor.Account, "acceptGuard", map[string]any{"uuid": uuid})
	call(captain.Account, "getGuard", map[string]any{"uuid": uuid})
	call(donor.Account, "getUnionShipInfo", nil)
	if path := os.Getenv("SHIGUANG_SEA_UNION_GUARD_WIRE_OUTPUT"); path != "" {
		raw, err := json.MarshalIndent(events, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
