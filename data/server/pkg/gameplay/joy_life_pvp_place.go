package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

func joyPVPVisible(p *JoyLifePVPParticipant, now int64) bool {
	return p != nil && p.Active && p.Visible && p.Place > 0 && p.LastMS+30000 > now
}
func joyPVPPosition(x, y, dx, dy float64, ms int64) map[string]any {
	return map[string]any{"x": strconv.FormatFloat(x, 'f', 5, 64), "y": strconv.FormatFloat(y, 'f', 5, 64), "dirX": strconv.FormatFloat(dx, 'f', 5, 64), "dirY": strconv.FormatFloat(dy, 'f', 5, 64), "time": ms}
}
func joyPVPFloat(x any) (float64, error) {
	v, err := strconv.ParseFloat(fmt.Sprint(x), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, Deny("invalid pvp position")
	}
	return v, nil
}
func joyPVPRoomUser(p *JoyLifePVPParticipant) any {
	return map[string]any{"playerData": p.PlayerData, "property": p.Property, "position": p.Position, "campId": p.Camp, "reviveTime": p.ReviveMS}
}
func (e *Engine) joyPVPRoom(r *JoyLifePVPRound, place int64) map[string]any {
	users := []any{}
	ids := []int64{}
	for id, v := range r.Members {
		if v.Place == place && joyPVPVisible(v, e.joyLifeNowMS()) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		users = append(users, joyPVPRoomUser(r.Members[id]))
	}
	owner := int64(0)
	if place > 0 && place < 5 {
		owner = place
	}
	captured := int64(0)
	if land := r.Territories[place]; land != nil {
		owner = land.Owner
		captured = land.CapturedMS
	}
	return map[string]any{"placeId": place, "campId": owner, "users": users, "seizeTime": captured}
}

type JoyLifePVPEvent struct {
	Subject, Place, Round, Period int64
	Camp                          int64
	Kind                          int
	HitSeq                        int64
	Data                          map[string]any
	Accounts                      []string
}

func (e *Engine) JoyLifePVPLifecycleCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, []string, []JoyLifePVPEvent, error) {
	server := Get(actor, 1061)
	round, _, _, _ := e.joyPVPClock()
	before, err := e.joyPVPBook(world, server)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	noticeCursor := int64(0)
	if previous := before.Rounds[round]; previous != nil {
		noticeCursor = previous.NoticeSequence
	}
	scoreBefore := int64(0)
	if previous := before.Rounds[round]; previous != nil {
		for _, n := range previous.CampScore {
			scoreBefore += n
		}
	}
	if op != "getPvpInfo" {
		if er := e.joyPVPAdvanceWorld(world, server); er != nil {
			return nil, nil, nil, nil, er
		}
		before, err = e.joyPVPBook(world, server)
		if err != nil {
			return nil, nil, nil, nil, err
		}
	}
	old := map[int64]int64{}
	priorLive := map[int64]bool{}
	if r := before.Rounds[round]; r != nil {
		for id, p := range r.Members {
			priorLive[id] = joyPVPVisible(p, e.joyLifeNowMS())
			if p.Active && p.Visible && p.Place > 0 {
				old[id] = p.Place
			}
		}
	}
	var out any
	var changed, notify []string
	if op == "attack" {
		out, changed, notify, err = e.joyPVPAttackCommand(world, actor, roles, args)
	} else if op == "enterPlace" || op == "leavePlace" || op == "move" {
		out, changed, notify, err = e.joyPVPPlaceCommand(world, actor, roles, op, args)
	} else {
		out, changed, notify, err = e.JoyLifePVPEntryCommand(world, actor, roles, op, args)
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if op == "getPvpInfo" {
		return out, changed, notify, nil, nil
	}
	book, err := e.joyPVPBook(world, server)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	r := book.Rounds[round]
	if r == nil {
		return out, changed, notify, nil, nil
	}
	mounts, err := e.joyMountWorld(world, server)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if p := r.Members[actor.ID]; p != nil {
		if !priorLive[actor.ID] && p.Place > 0 && p.Position != nil {
			x, _ := joyPVPFloat(p.Position["x"])
			y, _ := joyPVPFloat(p.Position["y"])
			p.Position = joyPVPPosition(x, y, 0, 0, e.joyLifeNowMS())
			p.MotionMS = e.joyLifeNowMS()
		}
		if op == "enterPvp" || op == "getPlaceInfo" {
			p.LastMS = e.joyLifeNowMS()
			p.Visible = p.Active && p.Place > 0
		}
		if op == "leavePvp" {
			p.Visible = false
		}
	}
	for id, p := range r.Members {
		m := mounts.Members[id]
		if !p.Active || p.LastMS+30000 <= e.joyLifeNowMS() || m == nil || m.Rank < 1 || m.Rank > 100 {
			p.Visible = false
		}
	}
	events := []JoyLifePVPEvent{}
	if op == "attack" {
		victim := r.Members[args.N("attackUserId")]
		hit := out.(map[string]any)
		private := victim.FailMsg
		events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: victim.ID, Place: old[victim.ID], Kind: 214182, HitSeq: victim.HitSeq, Data: private}, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: victim.ID, Place: old[victim.ID], Kind: 214188, HitSeq: victim.HitSeq, Data: map[string]any{"attack": []any{hit["attack"]}}})
	}
	for id, place := range old {
		p := r.Members[id]
		if !joyPVPVisible(p, e.joyLifeNowMS()) || p.Place != place {
			events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: id, Place: place, Kind: 214183})
		}
	}
	for id, p := range r.Members {
		if joyPVPVisible(p, e.joyLifeNowMS()) && old[id] != p.Place {
			events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: id, Place: p.Place, Kind: 214184})
		}
	}
	if p := r.Members[actor.ID]; p != nil && !priorLive[actor.ID] && joyPVPVisible(p, e.joyLifeNowMS()) && old[actor.ID] == p.Place {
		events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: actor.ID, Place: p.Place, Kind: 214190})
	}
	if op == "move" {
		p := r.Members[actor.ID]
		events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Subject: actor.ID, Place: p.Place, Kind: 214190})
	}
	if er := e.joyPVPAdvance(r, mounts, e.joyLifeNowMS()); er != nil {
		return nil, nil, nil, nil, er
	}
	occupied := map[int64]bool{}
	for _, member := range r.Members {
		if joyPVPVisible(member, e.joyLifeNowMS()) && member.Place >= 5 {
			occupied[member.Place] = true
		}
	}
	for place := range occupied {
		events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Place: place, Kind: 214186})
	}
	scoreAfter := int64(0)
	for _, n := range r.CampScore {
		scoreAfter += n
	}
	if scoreAfter != scoreBefore || op == "enterPvp" || op == "enterPlace" {
		events = append(events, JoyLifePVPEvent{Period: book.Period, Round: round, Kind: 214189})
	}
	_, _, _, finish := e.joyPVPClock()
	joyPVPTimeNotice(r, e.joyLifeNowMS(), finish*1000)
	events = append(events, joyPVPNoticeEvents(r, book.Period, noticeCursor)...)
	for i := range events {
		for id, p := range r.Members {
			m := mounts.Members[id]
			if m != nil && (events[i].Camp == 0 || events[i].Camp == p.Camp) && ((events[i].Kind == 214185 && joyPVPVisible(p, e.joyLifeNowMS())) || (events[i].Kind == 214182 && id == events[i].Subject) || (events[i].Kind != 214182 && id != events[i].Subject && joyPVPVisible(p, e.joyLifeNowMS()) && (p.Place == events[i].Place || events[i].Kind == 214189))) {
				events[i].Accounts = append(events[i].Accounts, m.Account)
			}
		}
		sort.Strings(events[i].Accounts)
	}
	if err = writePrivate(world, joyPVPKey(server), book); err != nil {
		return nil, nil, nil, nil, err
	}
	if op == "getPlaceInfo" {
		out.(map[string]any)["placeList"] = e.joyPVPMapList(r, mounts)
	}
	// Rebuild after visibility/lease refresh so reconnect returns the actor and real peers.
	if op == "enterPvp" || op == "enterPlace" {
		p := r.Members[actor.ID]
		out.(map[string]any)["place"] = e.joyPVPRoom(r, p.Place)
	}
	return out, changed, notify, events, nil
}
func (e *Engine) joyPVPPlaceCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, []string, error) {
	// Reuse current-window, entry, and actual mount/governance eligibility checks.
	_, _, battle, _ := e.joyPVPClock()
	if e.Sec() < battle {
		return nil, nil, nil, Deny("pvp preparation; movement unavailable")
	}
	view, changed, notify, err := e.JoyLifePVPEntryCommand(world, actor, roles, "getPlaceInfo", args)
	if err != nil {
		return nil, nil, nil, err
	}
	book, err := e.joyPVPBook(world, Get(actor, 1061))
	if err != nil {
		return nil, nil, nil, err
	}
	round, _, _, _ := e.joyPVPClock()
	r := book.Rounds[round]
	if r.Ended {
		return nil, nil, nil, Deny("pvp round ended")
	}
	p := r.Members[actor.ID]
	now := e.joyLifeNowMS()
	if p == nil || !p.Active {
		return nil, nil, nil, Deny("enter pvp first")
	}
	if p.PlayerData == nil {
		p.PlayerData = map[string]any{"userId": actor.ID, "nickName": actor.Attributes["7001"], "decoration": Get(actor, 4003), "serverId": Get(actor, 1061)}
	}
	out := map[string]any{"camp": view.(map[string]any)["camp"]}
	if gameconfig.Number(p.Property["hp"]) <= 0 {
		if op != "enterPlace" || args.N("placeId") != p.Camp {
			return nil, nil, nil, Deny("recover at home first")
		}
		if now >= p.ReviveMS {
			p.Property["hp"] = p.Property["totalHp"]
			p.ReviveMS = 0
			p.FailMsg = nil
		}
	}
	if now < p.ReviveMS && op != "enterPlace" {
		return nil, nil, nil, Deny("pvp recovering")
	}
	switch op {
	case "enterPlace":
		place := args.N("placeId")
		row := e.joyLifeConfig("JoylifePvpPlace", "id", place)
		if row == nil || place < 1 || place > 18 || row.N("type") < 5 && row.N("type") != p.Camp {
			return nil, nil, nil, Deny("invalid pvp place")
		}
		if p.Place != place {
			if now < p.TransferMS {
				return nil, nil, nil, Deny("pvp transfer cooldown")
			}
			p.Place = place
			p.Position = joyPVPPosition(750, 900, 0, 0, now)
			p.TransferMS = now + 60000
			p.MotionMS = now
			p.MoveBudget = 5
		}
		p.Visible = true
		p.LastMS = now
		out["placeId"], out["transferTime"] = p.Place, p.TransferMS
	case "leavePlace":
		if p.Place == 0 {
			return nil, nil, nil, Deny("not in pvp place")
		}
		if now < p.TransferMS {
			return nil, nil, nil, Deny("pvp transfer cooldown")
		}
		p.Place = 0
		p.Visible = false
		p.Position = nil
		p.LastMS = now
		out["placeId"] = int64(0)
	case "move":
		if !joyPVPVisible(p, now) || p.Position == nil {
			return nil, nil, nil, Deny("pvp presence expired; reenter")
		}
		pos, ok := args["position"].(map[string]any)
		if !ok || len(pos) != 5 {
			return nil, nil, nil, Deny("invalid pvp position")
		}
		vals := map[string]float64{}
		for _, k := range []string{"x", "y", "dirX", "dirY", "time"} {
			v, er := joyPVPFloat(pos[k])
			if er != nil {
				return nil, nil, nil, er
			}
			vals[k] = v
		}
		ms := int64(vals["time"])
		oldMS := gameconfig.Number(p.Position["time"])
		if vals["time"] != float64(ms) || ms < oldMS || ms < now-5000 || ms > now+5000 || math.Hypot(vals["dirX"], vals["dirY"]) > 1.00001 {
			return nil, nil, nil, Deny("invalid pvp movement time/direction")
		}
		x, _ := joyPVPFloat(p.Position["x"])
		y, _ := joyPVPFloat(p.Position["y"])
		row := e.joyLifeConfig("JoylifePvpPlace", "id", p.Place)
		elapsed := now - p.MotionMS
		if elapsed < 0 {
			elapsed = 0
		}
		if row == nil || math.Hypot(vals["x"]-750, vals["y"]-900) > float64(row.N("radius"))+2 || math.Hypot(vals["x"]-x, vals["y"]-y) > math.Min(50, p.MoveBudget+10*float64(elapsed)/1000) {
			return nil, nil, nil, Deny("pvp movement exceeds speed or bounds")
		}
		if ms == oldMS && (vals["x"] != x || vals["y"] != y) {
			return nil, nil, nil, Deny("conflicting pvp movement replay")
		}
		p.MoveBudget = math.Min(50, p.MoveBudget+10*float64(elapsed)/1000) - math.Hypot(vals["x"]-x, vals["y"]-y)
		p.MotionMS = now
		p.Position = joyPVPPosition(vals["x"], vals["y"], vals["dirX"], vals["dirY"], ms)
		p.LastMS = now
		out["position"] = p.Position
	default:
		return nil, nil, nil, Deny("unsupported pvp place operation")
	}
	if err = writePrivate(world, joyPVPKey(Get(actor, 1061)), book); err != nil {
		return nil, nil, nil, err
	}
	return out, changed, notify, nil
}

type JoyLifePVPPlacePush struct {
	Engine                  *Engine
	World                   string
	Server, Audience, Round int64
	Event                   JoyLifePVPEvent
}

func (p *JoyLifePVPPlacePush) SharedAccount() string { return p.World }
func (p *JoyLifePVPPlacePush) Refresh(world *storage.Role) (int, any, error) {
	b, err := p.Engine.joyPVPBook(world, p.Server)
	if err != nil {
		return 0, nil, err
	}
	round, _, _, _ := p.Engine.joyPVPClock()
	if p.Event.Kind == 214179 {
		return joyPVPEndPush(b, p.Event, p.Audience, round)
	}
	if round != p.Round || b.Period != p.Event.Period {
		return 0, nil, nil
	}
	r := b.Rounds[round]
	if r == nil {
		return 0, nil, nil
	}
	now := p.Engine.joyLifeNowMS()
	aud := r.Members[p.Audience]
	sub := r.Members[p.Event.Subject]
	if p.Event.Kind == 214185 {
		if !joyPVPVisible(aud, now) || (p.Event.Camp != 0 && p.Event.Camp != aud.Camp) {
			return 0, nil, nil
		}
		return 214185, p.Event.Data, nil
	}
	if p.Event.Kind == 214186 || p.Event.Kind == 214189 {
		if !joyPVPVisible(aud, now) {
			return 0, nil, nil
		}
		if p.Event.Kind == 214189 {
			return 214189, joyPVPCampScores(r), nil
		}
		if aud.Place != p.Event.Place {
			return 0, nil, nil
		}
		mounts, er := p.Engine.joyMountWorld(world, p.Server)
		if er != nil {
			return 0, nil, er
		}
		return 214186, p.Engine.joyPVPSeizeView(r, mounts, p.Event.Place, now), nil
	}
	if p.Event.Kind == 214182 || p.Event.Kind == 214188 {
		if aud == nil || !aud.Active || sub == nil || sub.HitSeq != p.Event.HitSeq || sub.FailMsg == nil {
			return 0, nil, nil
		}
		if p.Event.Kind == 214182 {
			if p.Audience != p.Event.Subject {
				return 0, nil, nil
			}
			return 214182, p.Event.Data, nil
		}
		if !joyPVPVisible(aud, now) || aud.Place != p.Event.Place {
			return 0, nil, nil
		}
		return 214188, p.Event.Data, nil
	}
	if !joyPVPVisible(aud, now) || aud.Place != p.Event.Place || p.Audience == p.Event.Subject {
		return 0, nil, nil
	}
	switch p.Event.Kind {
	case 214183:
		if joyPVPVisible(sub, now) && sub.Place == p.Event.Place {
			return 0, nil, nil
		}
		kind := int64(0)
		if sub != nil && gameconfig.Number(sub.Property["hp"]) <= 0 {
			kind = 2
		}
		return 214183, map[string]any{"userId": p.Event.Subject, "type": kind}, nil
	case 214184:
		if !joyPVPVisible(sub, now) || sub.Place != p.Event.Place {
			return 0, nil, nil
		}
		return 214184, map[string]any{"user": joyPVPRoomUser(sub)}, nil
	case 214190:
		users := []any{}
		for id, v := range r.Members {
			if joyPVPVisible(v, now) && v.Place == p.Event.Place {
				users = append(users, map[string]any{"userId": id, "position": v.Position})
			}
		}
		return 214190, map[string]any{"userList": users}, nil
	}
	return 0, nil, nil
}
