package gameplay

import (
	"encoding/json"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"testing"
	"time"
)

func TestHorseRoomTwoPlayersDurableAndInviteOnce(t *testing.T) {
	cfg, err := gameconfig.Load("../gameconfig/data")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1792580000, 0)
	e := &Engine{Config: cfg, Now: func() time.Time { return now }}
	shared := &storage.Role{Attributes: map[string]any{}}
	players := []*storage.Role{{ID: 12000000001, Account: "room_owner", Attributes: map[string]any{}}, {ID: 12000000002, Account: "room_guest", Attributes: map[string]any{}}}
	for _, r := range players {
		r.Set(Key(2004, 8006), 1)
		r.Set(Key(13005, 168001), 1000)
	}
	call := func(actor *storage.Role, op string, args map[string]int64, ok bool) *HorseRoomResult {
		t.Helper()
		raw, _ := json.Marshal(shared)
		var working storage.Role
		_ = json.Unmarshal(raw, &working)
		out, err := e.HorseRoomCommand(&working, actor, op, args)
		if (err == nil) != ok {
			t.Fatalf("%s: %v", op, err)
		}
		if err == nil {
			shared = &working
			e.ApplyHorseRoomReceipt(actor, out)
		}
		return out
	}
	owner, guest := players[0], players[1]
	id := call(owner, "createRoom", map[string]int64{"multi": 1}, true).Data.(map[string]any)["roomId"].(int64)
	call(guest, "joinRoom", map[string]int64{"roomId": id, "inviter": 999}, false)
	join := map[string]int64{"roomId": id, "inviter": owner.ID}
	call(guest, "joinRoom", join, true)
	call(guest, "joinRoom", join, true)
	call(owner, "enter", nil, true)
	if Get(owner, 9302) != 1 || Get(guest, 13302) != 1 {
		t.Fatal("invitation not projected exactly once")
	}
	call(guest, "startRoom", nil, false)
	call(owner, "startRoom", nil, false)
	call(guest, "prepare", map[string]int64{"isPrepare": 1}, true)
	started := call(owner, "startRoom", nil, true)
	matchID := started.MatchID
	if matchID == 0 {
		t.Fatal("missing shared match")
	}
	call(owner, "startRoom", nil, true)
	for round := int64(0); round < 3; round++ {
		args := map[string]int64{"matchId": matchID, "roundIndex": round, "horseTypeTid": round + 1}
		for _, r := range players {
			call(r, "selectHorse", args, true)
		}
		call(owner, "aiSelectHorse", args, true)
		call(owner, "startRound", args, true)
		now = now.Add(10 * time.Second)
		for _, r := range players {
			refreshed := call(r, "useVipRefresh", args, true)
			if len(refreshed.Deliveries) != 1 || refreshed.Deliveries[0].Account != r.Account || refreshed.Deliveries[0].Push.Code != 5174002 {
				t.Fatal("refresh leaked private slots to another player")
			}
			// Reload the durable shared record before retrying the request.
			raw, _ := json.Marshal(shared)
			shared = &storage.Role{}
			_ = json.Unmarshal(raw, shared)
			call(r, "useVipRefresh", args, false)
		}
		call(guest, "endRaceGame", args, false)
		now = now.Add(60 * time.Second)
		call(owner, "endRaceGame", args, true)
		if round < 2 {
			// A faster peer may already select next round before the guest's
			// previous round-end request arrives.
			call(owner, "selectHorse", map[string]int64{"matchId": matchID, "roundIndex": round + 1, "horseTypeTid": round + 2}, true)
		}
		call(guest, "endRaceGame", args, true)
		// Serialize shared storage between rounds, as on process restart.
		raw, _ := json.Marshal(shared)
		shared = &storage.Role{}
		_ = json.Unmarshal(raw, shared)
	}
	for _, r := range players {
		if Get(r, 14302) != 1 || Get(r, 8302) != 1 || Get(r, Key(13005, 168001)) != 1000 {
			t.Fatal("free room settlement changed currency or lost completion")
		}
		call(r, "enter", nil, true)
		if Get(r, 14302) != 1 {
			t.Fatal("reconnect repeated completion")
		}
	}
	call(guest, "leaveRoom", nil, true)
	call(guest, "joinRoom", join, true)
	call(owner, "enter", nil, true)
	if Get(owner, 9302) != 1 {
		t.Fatal("rejoin repeated invitation")
	}
	call(guest, "kickPlayer", map[string]int64{"targetPlayerId": owner.ID}, false)
	call(owner, "kickPlayer", map[string]int64{"targetPlayerId": guest.ID}, true)
	late := &storage.Role{ID: 12000000003, Account: "room_late", Attributes: map[string]any{}}
	late.Set(Key(2004, 8006), 1)
	joined := call(late, "joinRoom", join, true)
	if joined.MatchID != 0 {
		t.Fatal("new member resumed a race they never played")
	}
	call(late, "endRaceGame", map[string]int64{"matchId": matchID, "roundIndex": 2}, false)
	if Get(late, 14302) != 0 {
		t.Fatal("new member claimed past match")
	}
}
