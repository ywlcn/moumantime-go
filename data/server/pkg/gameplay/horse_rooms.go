package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
)

// Room state has one durable owner, separate from each player's currencies.
// Local friend races are free (wire multi=0); solo arenas retain their fees.
type HorseRoomMember struct {
	PlayerID int64  `json:"playerId" msgpack:"playerId"`
	Name     string `json:"name" msgpack:"name"`
	Prepare  bool   `json:"prepare" msgpack:"prepare"`
	Account  string `json:"account" msgpack:"-"`
}
type HorseRoom struct {
	ID      int64              `json:"roomId" msgpack:"roomId"`
	Owner   int64              `json:"roomOwner" msgpack:"roomOwner"`
	Begin   bool               `json:"begin" msgpack:"begin"`
	Members []*HorseRoomMember `json:"playerInfoList" msgpack:"playerInfoList"`
	Updated int64              `json:"updated" msgpack:"-"`
	Match   *HorseMatch        `json:"match,omitempty" msgpack:"-"`
	Claimed map[int64]bool     `json:"claimed,omitempty" msgpack:"-"`
}
type HorseRoomReceipt struct {
	Inviter   int64 `json:"inviter"`
	Invites   int64 `json:"invites"`
	Completed int64 `json:"completed"`
	Wins      int64 `json:"wins"`
	Day       int64 `json:"day"`
	Daily     int64 `json:"daily"`
}
type HorseRoomLedger struct {
	Sequence int64                       `json:"sequence"`
	Rooms    map[int64]*HorseRoom        `json:"rooms"`
	Receipts map[int64]*HorseRoomReceipt `json:"receipts"`
}
type HorseRoomDelivery struct {
	Account string
	Push    HorsePush
}
type HorseRoomResult struct {
	Data       any
	Deliveries []HorseRoomDelivery
	Receipt    HorseRoomReceipt
	MatchID    int64
	MatchStart int64
}

func (l *HorseRoomLedger) receipt(id int64) *HorseRoomReceipt {
	if l.Receipts[id] == nil {
		l.Receipts[id] = &HorseRoomReceipt{}
	}
	return l.Receipts[id]
}
func (l *HorseRoomLedger) roomFor(id int64) *HorseRoom {
	for _, room := range l.Rooms {
		for _, member := range room.Members {
			if member.PlayerID == id {
				return room
			}
		}
	}
	return nil
}

func (e *Engine) HorseRoomBusy(shared *storage.Role, id int64) (bool, error) {
	l, err := readPrivate[HorseRoomLedger](shared, "horse:rooms")
	if err != nil {
		return false, err
	}
	room := l.roomFor(id)
	return room != nil && e.Sec()-room.Updated <= 3600, nil
}
func horseRoomPublic(room *HorseRoom) any {
	if room == nil {
		return nil
	}
	members := []any{}
	for _, member := range room.Members {
		members = append(members, map[string]any{"playerId": member.PlayerID, "name": member.Name, "prepare": member.Prepare, "wechatAvatar": "", "wechatName": ""})
	}
	return map[string]any{"roomId": room.ID, "roomOwner": room.Owner, "begin": room.Begin, "playerInfoList": members}
}

// Must run under the shared record's storage transaction. Caller projects the
// monotonic receipt into the player's transaction after this commit. Retrying
// that projection cannot repeat a completion or invitation.
func (e *Engine) HorseRoomCommand(shared, actor *storage.Role, op string, args map[string]int64) (*HorseRoomResult, error) {
	if Get(actor, Key(2004, 8006)) == 0 {
		return nil, Deny("horse racing locked")
	}
	l, err := readPrivate[HorseRoomLedger](shared, "horse:rooms")
	if err != nil {
		return nil, err
	}
	if l.Rooms == nil {
		l.Rooms = map[int64]*HorseRoom{}
	}
	if l.Receipts == nil {
		l.Receipts = map[int64]*HorseRoomReceipt{}
	}
	for id, room := range l.Rooms {
		if room.Claimed == nil {
			room.Claimed = map[int64]bool{}
		}
		if e.Sec()-room.Updated > 3600 {
			delete(l.Rooms, id)
		}
	}
	room := l.roomFor(actor.ID)
	if op == "createRoom" || op == "joinRoom" {
		solo, err := readPrivate[HorseMatch](actor, "horse:match")
		if err != nil {
			return nil, err
		}
		if solo.ID != 0 && !solo.Claimed && e.Sec()*1000-solo.Created < 600000 {
			return nil, Deny("finish solo race before joining room")
		}
	}
	out := &HorseRoomResult{Data: map[string]any{}}
	notify := func(target *HorseRoom, code int64, data any) {
		for _, member := range target.Members {
			out.Deliveries = append(out.Deliveries, HorseRoomDelivery{member.Account, HorsePush{code, data}})
		}
	}
	switch op {
	case "createRoom":
		if room != nil {
			out.Data = horseRoomPublic(room)
			break
		}
		if len(l.Rooms) >= 256 {
			return nil, Deny("horse rooms temporarily full")
		}
		if multi := args["multi"]; multi < 0 || multi > 4 {
			return nil, Deny("invalid room arena")
		}
		l.Sequence = max(l.Sequence+1, e.Sec()*1000)
		name, _ := actor.Attributes["7001"].(string)
		room = &HorseRoom{ID: l.Sequence, Owner: actor.ID, Updated: e.Sec(), Members: []*HorseRoomMember{{PlayerID: actor.ID, Name: name, Account: actor.Account, Prepare: true}}, Claimed: map[int64]bool{}}
		l.Rooms[room.ID] = room
		out.Data = horseRoomPublic(room)
	case "joinRoom":
		target := l.Rooms[args["roomId"]]
		if target == nil {
			return nil, Deny("horse room not found")
		}
		if room != nil {
			if room.ID != target.ID {
				return nil, Deny("leave current room first")
			}
			out.Data = horseRoomPublic(room)
			break
		}
		if target.Begin || len(target.Members) >= 4 {
			return nil, Deny("horse room unavailable")
		}
		inviter := args["inviter"]
		if inviter != 0 {
			valid := false
			for _, member := range target.Members {
				valid = valid || member.PlayerID == inviter
			}
			if !valid || inviter == actor.ID {
				return nil, Deny("invalid horse inviter")
			}
			if receipt := l.receipt(actor.ID); receipt.Inviter == 0 && Get(actor, 13302) == 0 {
				receipt.Inviter = inviter
				l.receipt(inviter).Invites++
			}
		}
		name, _ := actor.Attributes["7001"].(string)
		member := &HorseRoomMember{PlayerID: actor.ID, Name: name, Account: actor.Account}
		target.Members = append(target.Members, member)
		room = target
		notify(room, 720001, map[string]any{"playerId": member.PlayerID, "name": member.Name, "prepare": false, "wechatName": "", "wechatAvatar": ""})
		out.Data = horseRoomPublic(room)
	case "enter":
		status := int64(0)
		if room != nil {
			status = 2
		}
		out.Data = map[string]any{"state": status, "roomInfo": horseRoomPublic(room)}
	case "prepare":
		if room == nil || room.Begin || args["isPrepare"] < 0 || args["isPrepare"] > 1 {
			return nil, Deny("room preparation unavailable")
		}
		for _, member := range room.Members {
			if member.PlayerID == actor.ID {
				member.Prepare = args["isPrepare"] == 1
				notify(room, 720004, map[string]any{"playerId": actor.ID, "prepare": member.Prepare})
			}
		}
	case "kickPlayer", "leaveRoom":
		if room == nil {
			if op == "leaveRoom" {
				break
			}
			return nil, Deny("not in a horse room")
		}
		if room.Begin && op == "kickPlayer" {
			return nil, Deny("finish the room race first")
		}
		target := actor.ID
		code := int64(720002)
		if op == "kickPlayer" {
			if room.Owner != actor.ID || args["targetPlayerId"] == actor.ID {
				return nil, Deny("only owner may remove another member")
			}
			target = args["targetPlayerId"]
			code = 720003
		}
		index := -1
		for i, member := range room.Members {
			if member.PlayerID == target {
				index = i
			}
		}
		if index < 0 {
			return nil, Deny("room member not found")
		}
		owner := room.Owner
		if target == owner {
			for _, member := range room.Members {
				if member.PlayerID != target {
					owner = member.PlayerID
					break
				}
			}
		}
		notify(room, code, map[string]any{"playerId": target, "ownerId": owner})
		room.Members = append(room.Members[:index], room.Members[index+1:]...)
		if room.Match != nil {
			room.Claimed[target] = true // Leaving forfeits this free match's completion credit.
			for _, player := range room.Match.Players {
				if player.PlayerID == target {
					player.Bot = true
				}
			}
		}
		room.Owner = owner
		if len(room.Members) == 0 {
			delete(l.Rooms, room.ID)
		}
		room = l.roomFor(actor.ID)
	case "startRoom":
		if room == nil || room.Owner != actor.ID {
			return nil, Deny("only room owner may start")
		}
		if room.Begin {
			notify(room, 5174101, room.Match)
			break
		}
		for _, member := range room.Members {
			if !member.Prepare {
				return nil, Deny("room member not ready")
			}
		}
		// Build a fresh free race without touching any player's paid solo match.
		tmp := &storage.Role{ID: actor.ID, Attributes: map[string]any{}}
		tmp.Set(Key(2004, 8006), 1)
		match, err := e.HorseNew(tmp, 0)
		if err != nil {
			return nil, err
		}
		l.Sequence = max(l.Sequence+1, e.Sec()*1000)
		match.ID = l.Sequence
		for i, member := range room.Members {
			match.Players[i].PlayerID = member.PlayerID
			match.Players[i].Bot = false
		}
		room.Match = match
		room.Begin = true
		room.Claimed = map[int64]bool{}
		notify(room, 5174101, match)
	default:
		if room == nil || room.Match == nil || room.Match.ID != args["matchId"] {
			return nil, Deny("room race not found")
		}
		participated := false
		for _, player := range room.Match.Players {
			participated = participated || player.PlayerID == actor.ID
		}
		if !participated {
			return nil, Deny("player did not participate in this race")
		}
		// Work on a private role copy; only free-room completion receipts leave
		// this transaction. No currency or paid-arena changes are projected.
		raw, err := json.Marshal(actor)
		if err != nil {
			return nil, err
		}
		var working storage.Role
		if err = json.Unmarshal(raw, &working); err != nil {
			return nil, err
		}
		room.Match.Claimed = room.Claimed[actor.ID]
		if err = writePrivate(&working, "horse:match", room.Match); err != nil {
			return nil, err
		}
		before := Get(&working, 14302)
		wins := Get(&working, 6302)
		var data any
		var pushes []HorsePush
		if op == "useVipRefresh" {
			data, pushes, err = e.HorseActivity(&working, op, args)
		} else {
			data, pushes, err = e.HorseCommand(&working, op, args)
		}
		if err != nil {
			return nil, err
		}
		match, err := readPrivate[HorseMatch](&working, "horse:match")
		if err != nil {
			return nil, err
		}
		room.Match = &match
		room.Claimed[actor.ID] = match.Claimed
		if Get(&working, 14302) > before {
			receipt := l.receipt(actor.ID)
			receipt.Completed++
			receipt.Wins += Get(&working, 6302) - wins
			day := (e.Sec() + 28800) / 86400
			if receipt.Day != day {
				receipt.Day = day
				receipt.Daily = 0
			}
			receipt.Daily++
		}
		out.Data = data
		for _, push := range pushes {
			if push.Code == 5174002 {
				out.Deliveries = append(out.Deliveries, HorseRoomDelivery{actor.Account, push})
			} else {
				notify(room, push.Code, push.Data)
			}
		}
		all := true
		for _, member := range room.Members {
			all = all && room.Claimed[member.PlayerID]
		}
		if all {
			room.Begin = false
			for _, member := range room.Members {
				member.Prepare = member.PlayerID == room.Owner
			}
		}
	}
	if room != nil {
		room.Updated = e.Sec()
		if room.Match != nil && !room.Claimed[actor.ID] {
			for _, player := range room.Match.Players {
				if player.PlayerID == actor.ID {
					out.MatchID = room.Match.ID
					out.MatchStart = room.Match.Created
				}
			}
		}
	}
	out.Receipt = *l.receipt(actor.ID)
	if err = writePrivate(shared, "horse:rooms", &l); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Engine) ApplyHorseRoomReceipt(r *storage.Role, result *HorseRoomResult) {
	e.HorseDaily(r)
	for _, counter := range []struct {
		name        string
		total, attr int64
	}{
		{"invites", result.Receipt.Invites, 9302}, {"completed", result.Receipt.Completed, 14302}, {"wins", result.Receipt.Wins, 6302},
	} {
		key := "horse:room-applied:" + counter.name
		if n := counter.total - state(r)[key]; n > 0 {
			r.Set(counter.attr, Get(r, counter.attr)+n)
			state(r)[key] = counter.total
		}
	}
	if result.Receipt.Inviter != 0 {
		r.Set(13302, 1)
	}
	day := (e.Sec() + 28800) / 86400
	if day == result.Receipt.Day {
		key := "horse:room-daily-applied"
		if state(r)["horse:room-daily-day"] < day {
			state(r)["horse:room-daily-day"] = day
			state(r)[key] = 0
		}
		if n := result.Receipt.Daily - state(r)[key]; n > 0 {
			r.Set(8302, Get(r, 8302)+n)
			state(r)[key] = result.Receipt.Daily
		}
	}
	if result.MatchID != 0 {
		r.Set(11302, result.MatchID)
		r.Set(12302, result.MatchStart)
	} else if Get(r, 11302) >= 1000000000000 {
		r.Set(11302, 0)
		r.Set(12302, 0)
	}
}
