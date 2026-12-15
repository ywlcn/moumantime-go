package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type WarMassMember struct {
	RoleID             int64
	Account            string
	Stats              WarSoldierStats
	StartTime, Arrival int64
	Path               []int64
	RewardEligible     bool
}
type WarMassRoom struct {
	ID, UnionID, LeaderID, EventTid, City, Triggered, End int64
	Members                                               map[int64]*WarMassMember
	Finished                                              bool
	Win                                                   bool
	Awards                                                map[int64]*Award
	GiftID                                                int64
	Invited                                               map[int64]bool
}
type WarMassWorld struct {
	Last         int64
	Rooms        map[int64]*WarMassRoom
	DiscoveryDay map[int64]int64
}

type WarMassPush struct {
	World  string
	MassID int64
}

func (n *WarMassPush) SharedAccount() string { return n.World }
func (n *WarMassPush) Refresh(shared *storage.Role) (int, any, error) {
	return RefreshWarMassPush(shared, n)
}

func RefreshWarMassPush(shared *storage.Role, notice *WarMassPush) (int, any, error) {
	v, err := readWarMass(shared)
	if err != nil {
		return 0, nil, err
	}
	room := v.Rooms[notice.MassID]
	if room == nil || room.Finished {
		return 80090254, notice.MassID, nil
	}
	return 80090253, warMassView(room), nil
}

func WarMassCompleted(shared *storage.Role) (map[int64]bool, error) {
	v, err := readWarMass(shared)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for id, r := range v.Rooms {
		if r.Finished {
			out[id] = true
		}
	}
	return out, nil
}

// Replayable room state is durable; these notifications are emitted after commit.
func WarMassDeliveries(shared *storage.Role, before map[int64]bool, guildID int64) ([]UnionShareDelivery, error) {
	v, err := readWarMass(shared)
	if err != nil {
		return nil, err
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.Guilds[guildID]
	if g == nil {
		return nil, nil
	}
	out := []UnionShareDelivery{}
	for _, room := range v.Rooms {
		if room.UnionID != guildID {
			continue
		}
		if !room.Finished {
			for _, m := range g.Members {
				out = append(out, UnionShareDelivery{Account: m.Account, OpCode: 80090253, Data: warMassView(room)})
			}
			continue
		}
		if before[room.ID] {
			continue
		}
		for _, m := range g.Members {
			out = append(out, UnionShareDelivery{Account: m.Account, OpCode: 80090254, Data: room.ID})
		}
		for _, m := range room.Members {
			out = append(out, UnionShareDelivery{Account: m.Account, OpCode: 20130104, Data: map[string]any{"record": map[string]any{"massId": room.ID, "eventTid": room.EventTid, "shareGiftId": room.GiftID, "win": room.Win}, "award": room.Awards[m.RoleID]}})
		}
		if room.GiftID > 0 {
			notices, er := UnionShareGiftDeliveries(shared, room.GiftID, true)
			if er != nil {
				return nil, er
			}
			out = append(out, notices...)
		}
	}
	return out, nil
}

func readWarMass(shared *storage.Role) (*WarMassWorld, error) {
	v, err := readPrivate[*WarMassWorld](shared, "war:mass")
	if v == nil {
		v = &WarMassWorld{}
	}
	if v.Rooms == nil {
		v.Rooms = map[int64]*WarMassRoom{}
	}
	if v.DiscoveryDay == nil {
		v.DiscoveryDay = map[int64]int64{}
	}
	return v, err
}
func WarMassParticipants(shared *storage.Role, actorID int64) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actorID)
	if g == nil {
		return nil, nil
	}
	set := map[string]bool{}
	for _, m := range g.Members {
		set[m.Account] = true
	}
	v, err := readWarMass(shared)
	if err != nil {
		return nil, err
	}
	for _, room := range v.Rooms {
		if room.UnionID == g.ID && !room.Finished {
			for _, m := range room.Members {
				set[m.Account] = true
			}
		}
	}
	out := []string{}
	for acc := range set {
		if acc != "" {
			out = append(out, acc)
		}
	}
	sort.Strings(out)
	return out, nil
}
func warMassView(m *WarMassRoom) any {
	return map[string]any{"massId": m.ID, "leaderId": m.LeaderID, "eventTid": m.EventTid, "eventCityTid": m.City, "triggerTime": m.Triggered, "endTime": m.End}
}
func warMassMembers(m *WarMassRoom) []any {
	ids := []int64{}
	for id := range m.Members {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := []any{}
	for _, id := range ids {
		x := m.Members[id]
		out = append(out, map[string]any{"power": x.Stats.Power, "teamInfo": map[string]any{"roleId": id, "soldierType": x.Stats.Kind, "count": x.Stats.Count, "soldierCount": x.Stats.Count, "state": int64(10), "targetType": int64(5), "targetParam": m.ID, "target": m.City, "food": int64(0), "startTime": x.StartTime, "endTime": x.Arrival, "pathList": x.Path}})
	}
	return out
}
func (e *Engine) warMassPath(r *storage.Role, city int64, path []int64) (int64, error) {
	if len(path) == 0 || len(path) > 200 || path[0] != Get(r, 21041) || path[len(path)-1] != city {
		return 0, Deny("mass path endpoints invalid")
	}
	seen := map[int64]bool{}
	for i, id := range path {
		row := e.Config.Get("WarCity", id)
		if row == nil || seen[id] {
			return 0, Deny("mass path invalid")
		}
		seen[id] = true
		if i > 0 {
			near := false
			for _, v := range e.Config.Get("WarCity", path[i-1]).A("near") {
				if gameconfig.Number(v) == id {
					near = true
					break
				}
			}
			if !near {
				return 0, Deny("mass path not adjacent")
			}
		}
	}
	return int64(len(path)) * e.Config.Constants.N("WAR_MOVE_DURATION"), nil
}

func (e *Engine) settleWarMass(shared *storage.Role, v *WarMassWorld, g *UnionData, roles map[string]*storage.Role) error {
	for _, room := range v.Rooms {
		if room.UnionID != g.ID || room.Finished {
			continue
		}
		if room.End == 0 {
			if room.Triggered+e.Config.Constants.N("MASS_DURATION") <= e.Sec() {
				room.Finished = true
			}
			continue
		}
		if room.End > e.Sec() {
			continue
		}
		active := []*WarMassMember{}
		for _, m := range room.Members {
			r := roles[m.Account]
			if r == nil {
				return ErrUnionParticipants
			}
			if _, ok := g.Members[m.RoleID]; ok && m.Arrival <= room.End {
				active = append(active, m)
			}
		}
		sort.Slice(active, func(i, j int) bool { return active[i].RoleID < active[j].RoleID })
		npc, err := e.WarMassNPC(room.EventTid)
		if err != nil {
			return err
		}
		enemy := []battle.Army{}
		for _, n := range npc {
			typ := e.Config.Get("SoldierType", n.Kind)
			enemy = append(enemy, battle.Army{Type: n.Kind, Count: n.Count, Power: n.SinglePower, Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")})
		}
		own := []battle.Army{}
		for _, m := range active {
			typ := e.Config.Get("SoldierType", m.Stats.Kind)
			own = append(own, battle.Army{Type: m.Stats.Kind, Count: m.Stats.Count, Power: float64(m.Stats.Power) / float64(m.Stats.Count), Restricts: typ.N("restrict_type"), RestrictRate: typ.N("restrict_rate")})
		}
		ownPower, enemyPower := battle.ArmyPower(own, enemy, 0, 0), battle.ArmyPower(enemy, own, 0, 0)
		_, leaderPresent := g.Members[room.LeaderID]
		room.Win = leaderPresent && len(active) >= int(e.Config.Constants.N("MASS_START_CON")) && ownPower >= enemyPower
		room.Awards = map[int64]*Award{}
		participants := map[int64]bool{}
		for _, m := range active {
			participants[m.RoleID] = true
		}
		report, _ := json.Marshal(map[string]any{"massId": room.ID, "eventTid": room.EventTid, "members": active, "npc": npc, "ownPower": ownPower, "enemyPower": enemyPower, "win": room.Win})
		for _, m := range room.Members {
			r := roles[m.Account]
			if r == nil {
				return ErrUnionParticipants
			}
			r.Set(Key(89041, m.Stats.Kind), 0)
			r.Set(Key(16043, room.ID), 0)
			// Local combat loss rule: one percent for victory, ten percent for defeat.
			// Only actually deployed war troops are lost; camp stock is not fabricated.
			if participants[m.RoleID] {
				divisor := int64(10)
				if room.Win {
					divisor = 100
				}
				loss := (m.Stats.Count + divisor - 1) / divisor
				r.Set(Key(90041, m.Stats.Kind), max(0, Get(r, Key(90041, m.Stats.Kind))-loss))
			}
			award := NewAward()
			if room.Win && participants[m.RoleID] && m.RewardEligible {
				row := e.Config.Get("GrabMassEvent", room.EventTid)
				ids, counts := row.A("mem_award"), row.A("mem_award_count")
				if m.RoleID == room.LeaderID {
					ids, counts = row.A("award"), row.A("award_count")
				}
				if err = e.sageGrantConfigured(r, award, ids, counts, 1); err != nil {
					return err
				}
			}
			room.Awards[m.RoleID] = award
		}
		journal, err := readPrivate[map[int64]*WarMassSettlement](shared, "war:mass-settlements")
		if err != nil {
			return err
		}
		if journal == nil {
			journal = map[int64]*WarMassSettlement{}
		}
		journal[room.ID] = &WarMassSettlement{ID: room.ID, UnionID: g.ID, SenderID: room.LeaderID, EventTid: room.EventTid, CompletedMS: e.Sec() * 1000, Win: room.Win, Report: string(report), Members: participants}
		if err = writePrivate(shared, "war:mass-settlements", journal); err != nil {
			return err
		}
		if room.Win {
			// Local simulation honor: ten per defeated configured mass level.
			if err = e.RecordUnionHonor(shared, roles, fmt.Sprintf("mass:%d", room.ID), g.ID, 10*max(int64(1), e.Config.Get("GrabMassEvent", room.EventTid).N("lv")), 0); err != nil {
				return err
			}
			room.GiftID, err = e.PublishUnionMassGift(shared, room.ID)
			if err != nil {
				return err
			}
			leader := room.Members[room.LeaderID]
			if leader == nil {
				return Deny("mass leader missing")
			}
			giftCounts := e.Config.Get("GrabMassEvent", room.EventTid).A("gift_count")
			if len(giftCounts) != 1 || gameconfig.Number(giftCounts[0]) < 1 {
				return Deny("mass gift quantity missing")
			}
			if err = e.Grant(roles[leader.Account], room.Awards[leader.RoleID], 110299, gameconfig.Number(giftCounts[0])); err != nil {
				return err
			}
		}
		room.Finished = true
		room.End = 0
	}
	return nil
}
func (e *Engine) WarMassCommand(shared, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if Get(actor, Key(2004, 5006)) == 0 || (op != "enter" && op != "ping" && Get(actor, Key(2004, 2013)) == 0) {
		return nil, Deny("mass locked")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := unions.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if op != "ping" && op != "getMassInfoList" && op != "getMemInfoList" && op != "delInvite" {
		if err = e.WarUnionQualification(g); err != nil {
			return nil, err
		}
	}
	v, err := readWarMass(shared)
	if err != nil {
		return nil, err
	}
	if err = e.settleWarMass(shared, v, g, roles); err != nil {
		return nil, err
	}
	save := func(out any) (any, error) {
		for _, m := range g.Members {
			r := roles[m.Account]
			if r == nil {
				return nil, ErrUnionParticipants
			}
			n := int64(0)
			for _, room := range v.Rooms {
				if room.UnionID == g.ID && !room.Finished {
					n++
				}
			}
			r.Set(21043, n)
		}
		return out, writePrivate(shared, "war:mass", v)
	}
	if op == "getEventList" {
		// Local discovery rule: entering the original event list discovers at most
		// one NPC event per real role per day, under the original weekly cap.
		day := (e.Sec() + 28800) / 86400
		week := (day + 3) / 7
		lastWeek := ((Get(actor, 12043)+28800)/86400 + 3) / 7
		count := Get(actor, 13043)
		if lastWeek != week {
			count = 0
		}
		exists := false
		for _, m := range v.Rooms {
			if m.LeaderID == actor.ID && !m.Finished {
				exists = true
			}
		}
		if !exists && v.DiscoveryDay[actor.ID] != day && count < e.Config.Constants.N("MASS_WEEK_TRIGGER_LIMIT") {
			city := Get(actor, 25041)
			if e.Config.Get("WarCity", city) != nil {
				power := int64(0)
				for _, t := range e.Config.Tables["SoldierType"] {
					k := t.N("tid")
					n := Get(actor, Key(90041, k))
					if n > 0 {
						p, er := e.WarSoldierProjection(actor, k, n)
						if er != nil {
							return nil, er
						}
						power += p.Power
					}
				}
				var selected gameconfig.Row
				for _, row := range e.Config.Tables["GrabMassEvent"] {
					if row.N("round") <= max(1, Get(actor, 52041)) && row.N("match_power") <= power && (selected == nil || row.N("match_power") > selected.N("match_power")) {
						selected = row
					}
				}
				if selected != nil {
					v.Last = max(v.Last+1, e.Sec()*1000)
					v.Rooms[v.Last] = &WarMassRoom{ID: v.Last, UnionID: g.ID, LeaderID: actor.ID, EventTid: selected.N("tid"), City: city, Triggered: e.Sec(), Members: map[int64]*WarMassMember{}, Invited: map[int64]bool{}}
					v.DiscoveryDay[actor.ID] = day
					actor.Set(12043, e.Sec())
					actor.Set(13043, count+1)
					actor.Set(27043, v.Last)
				}
			}
		}
	}
	if op == "getEventList" || op == "getMassInfoList" {
		ids := []int64{}
		for id, m := range v.Rooms {
			if m.UnionID == g.ID && !m.Finished {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			list = append(list, warMassView(v.Rooms[id]))
		}
		if op == "getEventList" {
			if err := e.WarPersonalSync(actor, true); err != nil {
				return nil, err
			}
			slots, err := WarPersonalSlots(actor)
			if err != nil {
				return nil, err
			}
			return save(map[string]any{"slotMsgList": slots, "massInfoList": list})
		}
		return save(list)
	}
	if op == "enter" || op == "ping" {
		if op == "ping" {
			if _, err := e.WarMovementTeams(actor); err != nil {
				return nil, err
			}
			return save(nil)
		}
		massList, teams := []any{}, []any{}
		activeKinds := map[int64]bool{}
		for _, room := range v.Rooms {
			if room.UnionID != g.ID || room.Finished {
				continue
			}
			if Get(actor, Key(2004, 2013)) != 0 {
				massList = append(massList, warMassView(room))
			}
			for _, member := range warMassMembers(room) {
				team := member.(map[string]any)["teamInfo"].(map[string]any)
				teams = append(teams, team)
				if team["roleId"].(int64) == actor.ID {
					activeKinds[team["soldierType"].(int64)] = true
				}
			}
		}
		movement, er := e.WarMovementTeams(actor)
		if er != nil {
			return nil, er
		}
		assault, er := WarAssaultTeams(actor)
		if er != nil {
			return nil, er
		}
		movement = append(movement, assault...)
		personal, err := WarPersonalArmySnapshot(actor)
		if err != nil {
			return nil, err
		}
		movement = append(movement, personal...)
		collectors, err := WarPersonalCollectSnapshot(actor)
		if err != nil {
			return nil, err
		}
		movement = append(movement, collectors...)
		movement = append(movement, WarPublicCollectTeams(shared, actor)...)
		fieldTeams, err := WarFieldTeams(actor)
		if err != nil {
			return nil, err
		}
		movement = append(movement, fieldTeams...)
		robbers, err := WarRobberTeams(actor)
		if err != nil {
			return nil, err
		}
		movement = append(movement, robbers...)
		for _, raw := range movement {
			team := raw.(map[string]any)
			kind := team["soldierType"].(int64)
			if !activeKinds[kind] {
				teams = append(teams, team)
				activeKinds[kind] = true
			}
		}
		for _, typ := range e.Config.Tables["SoldierType"] {
			kind := typ.N("tid")
			if activeKinds[kind] {
				continue
			}
			// The native search consumer visits every SoldierType, even locked ones.
			// Empty records complete its cache; they grant no troops or unlocks.
			teams = append(teams, WarHomeTeamView(actor, kind))
		}
		cities, defenderCounts, er := e.WarTerritoryProject(shared, actor, roles)
		if er != nil {
			return nil, er
		}
		robberSettle, err := WarRobberDrain(actor)
		if err != nil {
			return nil, err
		}
		// This is one optional appointment event, not a list or commander status.
		// The native client queues any truthy value; an empty array shows a false appointment.
		return save(map[string]any{"teamList": teams, "cityCampList": cities, "warCarList": WarOrderViews(shared, Get(actor, 63041)), "defenderCountList": defenderCounts, "moveList": append(WarHomeViews(roles), WarCapitalViews(shared)...), "cityRecordList": []any{}, "collectMsgList": WarPublicCollectView(shared, actor), "massInfoList": massList, "robberSettleList": robberSettle, "appointCommander": nil})
	}
	if op == "getMemInfoList" {
		out := []any{}
		for _, raw := range args.A("massIds") {
			m := v.Rooms[gameconfig.Number(raw)]
			if m == nil || m.UnionID != g.ID || m.Finished {
				return nil, Deny("mass not available")
			}
			out = append(out, map[string]any{"massId": m.ID, "memInfo": warMassMembers(m)})
		}
		return save(out)
	}
	room := v.Rooms[args.N("massId")]
	if room == nil || room.UnionID != g.ID || room.Finished {
		return nil, Deny("mass not available")
	}
	if op == "begin" || op == "join" {
		if Get(actor, 16042)%10 != 2 {
			return nil, Deny("mass battle stage closed")
		}
		if room.Members[actor.ID] != nil || len(room.Members) >= int(e.Config.Constants.N("MASS_MEM_LIMIT")) {
			return nil, Deny("mass already joined or full")
		}
		if op == "begin" {
			if room.LeaderID != actor.ID || room.End != 0 {
				return nil, Deny("mass cannot begin")
			}
		} else if room.End <= e.Sec() || room.LeaderID == actor.ID {
			return nil, Deny("mass cannot join")
		}
		kind, count := args.N("soldier"), args.N("count")
		if count <= 0 || count > Get(actor, Key(90041, kind)) || Get(actor, Key(89041, kind)) != 0 {
			return nil, Deny("actual war troops unavailable")
		}
		path := []int64{}
		for _, raw := range args.A("pathList") {
			path = append(path, gameconfig.Number(raw))
		}
		move, er := e.warMassPath(actor, room.City, path)
		if er != nil {
			return nil, er
		}
		if op == "begin" {
			times := e.Config.Constants.A("MASS_TIME_SELECT")
			idx := args.N("timeIdx")
			if idx < 0 || idx >= int64(len(times)) {
				return nil, Deny("invalid gathering time")
			}
			room.End = e.Sec() + gameconfig.Number(times[idx])
			if err = Spend(actor, e.Config.Constants.N("WAR_GRAB_ITEM"), e.Config.Constants.N("MASS_COST")); err != nil {
				return nil, err
			}
		}
		if e.Sec()+move >= room.End {
			return nil, Deny("arrival after gathering deadline")
		}
		stats, er := e.WarSoldierProjection(actor, kind, count)
		if er != nil {
			return nil, er
		}
		room.Members[actor.ID] = &WarMassMember{RoleID: actor.ID, Account: actor.Account, Stats: stats, StartTime: e.Sec(), Arrival: e.Sec() + move, Path: path, RewardEligible: true}
		actor.Set(Key(89041, kind), 10)
		if op == "join" {
			week := ((e.Sec()+28800)/86400 + 3) / 7
			last := ((Get(actor, 14043)+28800)/86400 + 3) / 7
			n := Get(actor, 15043)
			if week != last {
				n = 0
			}
			room.Members[actor.ID].RewardEligible = n < e.Config.Constants.N("MASS_MEM_AWARD_LIMIT")
			actor.Set(14043, e.Sec())
			actor.Set(15043, n+1)
		}
		return save(warMassView(room))
	}
	if op == "invite" {
		if actor.ID != room.LeaderID || room.End <= e.Sec() {
			return nil, Deny("mass invite unavailable")
		}
		for _, raw := range args.A("roleIdL") {
			id := gameconfig.Number(raw)
			if _, ok := g.Members[id]; !ok || id == actor.ID {
				return nil, Deny("invite must name actual union member")
			}
			room.Invited[id] = true
			member := g.Members[id]
			target := roles[member.Account]
			if target == nil {
				return nil, ErrUnionParticipants
			}
			target.Set(Key(16043, room.ID), e.Sec())
		}
		return save(nil)
	}
	if op == "delInvite" {
		delete(room.Invited, actor.ID)
		actor.Set(Key(16043, room.ID), 0)
		return save(nil)
	}
	return nil, Deny("unsupported mass operation")
}
