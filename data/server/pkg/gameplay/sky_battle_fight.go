package gameplay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const skyBattleCombatKey = "sky-battle:combat:v1"

type SkyBattleCombatTeam struct{ Wins, Losses, Until, Protect int64 }
type SkyBattleCombatReport struct {
	Time, Room, Attack, Defend int64
	Win                        bool
	IDs                        []string
	Results                    []battle.Result
	Brief                      []map[string]any
	AttackView, DefendView     map[string]any
	Read                       map[int64]bool
}
type SkyBattleCombat struct {
	Period, Sequence int64
	Teams            map[int64]*SkyBattleCombatTeam
	Reports          []*SkyBattleCombatReport
}

func (e *Engine) skyBattleCombat(shared *storage.Role) (*SkyBattleCombat, error) {
	p, _, _ := e.activityPeriod()
	v, err := readPrivate[*SkyBattleCombat](shared, e.skyBattleStateKey(skyBattleCombatKey))
	if err != nil {
		return nil, err
	}
	if v == nil || v.Period != p {
		v = &SkyBattleCombat{Period: p, Teams: map[int64]*SkyBattleCombatTeam{}, Reports: []*SkyBattleCombatReport{}}
	}
	return v, nil
}
func skyCombatTeam(v *SkyBattleCombat, id int64) *SkyBattleCombatTeam {
	if v.Teams[id] == nil {
		v.Teams[id] = &SkyBattleCombatTeam{}
	}
	return v.Teams[id]
}
func (e *Engine) skyBattleCombatView(shared *storage.Role, team *SkyBattleTeam, entry SkyBattleRoomTeam, rank int64, pos any) (map[string]any, error) {
	v, err := e.skyBattleCombat(shared)
	if err != nil {
		return nil, err
	}
	s := skyCombatTeam(v, team.ID)
	return map[string]any{"teamBaseInfo": skyBattleTeamView(team, false), "controlPlayerId": team.Controller, "floor": entry.Floor, "rank": rank, "defeatedNum": s.Wins, "reviveNum": s.Losses, "lastBattleTime": s.Until, "protectEndTime": s.Protect, "posInfo": pos}, nil
}
func (e *Engine) SkyBattleFightAccounts(shared, actor *storage.Role, target int64) (map[string]int64, error) {
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, err
	}
	a, b := w.Teams[w.Membership[actor.ID]], w.Teams[target]
	if a == nil || b == nil || a.ID == b.ID {
		return nil, Deny("sky battle opponent missing")
	}
	out := map[string]int64{}
	for _, team := range []*SkyBattleTeam{a, b} {
		for _, m := range team.Members {
			if m.Account == "" {
				return nil, Deny("sky battle account missing")
			}
			out[m.Account] = m.PlayerID
		}
	}
	return out, nil
}
func (e *Engine) SkyBattleFight(shared, actor *storage.Role, roles map[string]*storage.Role, activity, target int64) (any, map[string]int64, any, error) {
	deny := func(s string) (any, map[string]int64, any, error) { return nil, nil, nil, Deny(s) }
	if activity != 805 || Get(actor, Key(2004, 8029)) == 0 || !e.skyBattleFightWindow() {
		return deny("sky battle fight unavailable")
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, nil, nil, err
	}
	a, b := w.Teams[w.Membership[actor.ID]], w.Teams[target]
	if a == nil || b == nil || a.ID == b.ID || a.Controller != actor.ID {
		return deny("sky battle controller/opponent invalid")
	}
	p, err := e.skyBattlePresence(shared)
	if err != nil {
		return nil, nil, nil, err
	}
	visit := p.Players[actor.ID]
	if visit == nil || visit.Spectating || visit.Team != a.ID || visit.Target != a.ID {
		return deny("sky battle room entry required")
	}
	book, err := readPrivate[*SkyBattleRoomBook](shared, e.skyBattleStateKey(skyBattleRoomKey))
	if err != nil {
		return nil, nil, nil, err
	}
	if book == nil || book.Period != w.Period {
		return deny("sky battle room expired")
	}
	var room *SkyBattleRoom
	var ae, be *SkyBattleRoomTeam
	for i := range book.Rooms {
		r := &book.Rooms[i]
		if r.ID == visit.Room {
			room = r
			for j := range r.Teams {
				if r.Teams[j].Team.ID == a.ID {
					ae = &r.Teams[j]
				}
				if r.Teams[j].Team.ID == b.ID {
					be = &r.Teams[j]
				}
			}
		}
	}
	if room == nil || ae == nil || be == nil || ae.Floor != be.Floor || ae.Floor >= 3 {
		return deny("sky battle teams not challengeable")
	}
	state, err := e.skyBattleCombat(shared)
	if err != nil {
		return nil, nil, nil, err
	}
	as, bs := skyCombatTeam(state, a.ID), skyCombatTeam(state, b.ID)
	now := e.skyBattleNowMS()
	if as.Until > now || bs.Until > now || bs.Protect > now {
		return deny("sky battle busy or protected")
	}
	build := func(team *SkyBattleTeam, order []int64) ([]battle.Team, error) {
		out := []battle.Team{}
		for _, id := range skyBattleOrderSlots(team, order) {
			if id == 0 {
				continue
			}
			idx := skyBattleFindMember(team, id)
			if idx < 0 {
				return nil, Deny("sky battle order stale")
			}
			r := roles[team.Members[idx].Account]
			if r == nil || r.ID != id {
				return nil, Deny("sky battle participant changed")
			}
			t, er := e.FormationBattleTeam(r, 1)
			if er != nil {
				return nil, er
			}
			t.RoleID = r.ID
			t.Name = team.Name
			out = append(out, t)
		}
		if len(out) == 0 {
			return nil, Deny("sky battle empty formation")
		}
		return out, nil
	}
	atk, err := build(a, a.AttackOrder)
	if err != nil {
		return nil, nil, nil, err
	}
	def, err := build(b, b.DefendOrder)
	if err != nil {
		return nil, nil, nil, err
	}
	oldFloor := ae.Floor
	state.Sequence++
	rec := &SkyBattleCombatReport{Time: max(now, state.Sequence+state.Period*1000), Room: room.ID, Attack: a.ID, Defend: b.ID, IDs: []string{}, Results: []battle.Result{}, Brief: []map[string]any{}, Read: map[int64]bool{}}
	if len(state.Reports) > 0 {
		rec.Time = max(rec.Time, state.Reports[len(state.Reports)-1].Time+1)
	}
	ai, di := 0, 0
	for ai < len(atk) && di < len(def) {
		result, er := battle.Run(e.Config, atk[ai], def[di], a.ID^b.ID^state.Sequence^int64(ai*10+di))
		if er != nil {
			return nil, nil, nil, er
		}
		raw, _ := json.Marshal([]any{w.Period, e.skyBattleSessionID(), state.Sequence, ai, di, result})
		hash := sha256.Sum256(raw)
		result.ReportID = "local" + hex.EncodeToString(hash[:])
		rec.IDs = append(rec.IDs, result.ReportID)
		rec.Results = append(rec.Results, result)
		ah, dh := result.RemainingHP[0], result.RemainingHP[1]
		if result.Win {
			dh = 0
		} else {
			ah = 0
		}
		rec.Brief = append(rec.Brief, map[string]any{"playerDataList": []any{map[string]any{"playerId": atk[ai].RoleID, "win": result.Win, "leftHp": ah, "maxHp": atk[ai].HP}, map[string]any{"playerId": def[di].RoleID, "win": !result.Win, "leftHp": dh, "maxHp": def[di].HP}}})
		if result.Win {
			atk[ai].HP = max(int64(1), ah)
			di++
		} else {
			def[di].HP = max(int64(1), dh)
			ai++
		}
	}
	rec.Win = di == len(def)
	as.Until = now + 10000
	bs.Until = now + 10000
	winner, loser, we, le := as, bs, ae, be
	if !rec.Win {
		winner, loser, we, le = bs, as, be, ae
	}
	winner.Wins++
	loser.Losses++
	loser.Protect = now + 20000
	// Local bounded first-points rule: 2 wins rise one floor; 2 losses descend.
	if winner.Wins >= 2 {
		we.Floor++
		we.ReachSeconds = (now / 1000) - e.skyBattleFightBegin()
		winner.Wins = 0
		winner.Losses = 0
	}
	if loser.Losses >= 2 {
		le.Floor = max(int64(1), le.Floor-1)
		loser.Wins = 0
		loser.Losses = 0
	}
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattleCombatKey), state); err != nil {
		return nil, nil, nil, err
	}
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattleRoomKey), book); err != nil {
		return nil, nil, nil, err
	}
	motion, err := e.skyBattleMotion(shared)
	if err != nil {
		return nil, nil, nil, err
	}
	ap, bp := motion.Positions[a.ID], motion.Positions[b.ID]
	if ap == nil || bp == nil {
		return deny("sky battle positions missing")
	}
	rec.AttackView, err = e.skyBattleCombatView(shared, a, *ae, skyBattleRoomRanks(room)[a.ID], skyBattlePositionView(ap))
	if err != nil {
		return nil, nil, nil, err
	}
	rec.DefendView, err = e.skyBattleCombatView(shared, b, *be, skyBattleRoomRanks(room)[b.ID], skyBattlePositionView(bp))
	if err != nil {
		return nil, nil, nil, err
	}
	state.Reports = append(state.Reports, rec)
	if len(state.Reports) > 200 {
		state.Reports = state.Reports[len(state.Reports)-200:]
	}
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattleCombatKey), state); err != nil {
		return nil, nil, nil, err
	}
	accounts := map[string]int64{}
	visit.LastSeen = now
	p.ControllerSeen[a.ID] = now
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), p); err != nil {
		return nil, nil, nil, err
	}
	for id, v := range p.Players {
		if v.Room == room.ID && now-v.LastSeen <= 30000 && v.Account != "" {
			_ = id
			accounts[v.Account] = 0
			if v.Target == a.ID && ae.Floor != oldFloor {
				accounts[v.Account] = ae.Floor
			}
			if v.Target == b.ID && be.Floor != oldFloor {
				accounts[v.Account] = be.Floor
			}
		}
	}
	notify := map[string]any{"activityId": 805, "roomId": room.ID, "time": rec.Time, "win": rec.Win, "reportIds": rec.IDs, "attackTeam": rec.AttackView, "defendTeam": rec.DefendView, "auto": false, "previousFloor": oldFloor}
	// BattlePop compares resulting myFloor with the pre-fight team floor.
	// The subsequent room notice carries authoritative post-fight team states.
	beforeA, beforeB := map[string]any{}, map[string]any{}
	for k, v := range rec.AttackView {
		beforeA[k] = v
	}
	for k, v := range rec.DefendView {
		beforeB[k] = v
	}
	beforeA["floor"], beforeB["floor"] = oldFloor, oldFloor
	return map[string]any{"win": rec.Win, "reportIds": rec.IDs, "time": rec.Time, "myFloor": ae.Floor, "targetFloor": be.Floor, "myTeam": beforeA, "targetTeam": beforeB}, accounts, notify, nil
}
func (e *Engine) SkyBattleCombatReplay(shared, actor *storage.Role, id string) (any, error) {
	if Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky battle locked")
	}
	for _, key := range []string{skyBattleCombatKey, skyBattleCombatKey + ":final"} {
		v, err := readPrivate[*SkyBattleCombat](shared, key)
		if err != nil {
			return nil, err
		}
		period, _, _ := e.activityPeriod()
		if v == nil || v.Period != period {
			continue
		}
		for _, r := range v.Reports {
			for i, x := range r.IDs {
				if x == id {
					return map[string]any{"fightResult": r.Results[i], "briefReport": r.Brief[i]}, nil
				}
			}
		}
	}
	return nil, Deny("sky battle replay expired")
}
func (e *Engine) SkyBattleReports(shared, actor *storage.Role, op string, args gameconfig.Row, times []int64, all bool) (any, error) {
	if args.N("activityId") != 805 || Get(actor, Key(2004, 8029)) == 0 {
		return nil, Deny("sky battle locked")
	}
	if args.N("zoneId") > 1 || args.N("timeId") != 0 && args.N("timeId") != 3 && args.N("timeId") != 5 {
		return nil, Deny("sky battle session unavailable")
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, err
	}
	session := args.N("timeId")
	if session == 0 {
		session = e.skyBattleSessionID()
	}
	key := skyBattleCombatKey
	if session == 5 {
		key += ":final"
	}
	v, err := readPrivate[*SkyBattleCombat](shared, key)
	period, _, _ := e.activityPeriod()
	if v == nil || v.Period != period {
		v = &SkyBattleCombat{Period: period, Teams: map[int64]*SkyBattleCombatTeam{}, Reports: []*SkyBattleCombatReport{}}
	}
	if err != nil {
		return nil, err
	}
	team := w.Membership[actor.ID]
	selected := map[int64]bool{}
	for _, t := range times {
		selected[t] = true
	}
	rows := []any{}
	unread := int64(0)
	for i := len(v.Reports) - 1; i >= 0; i-- {
		r := v.Reports[i]
		own := team != 0 && (r.Attack == team || r.Defend == team)
		if op != "getFeaturedReport" && !own {
			continue
		}
		if op == "markBattleReportRead" && (all || selected[r.Time]) {
			r.Read[actor.ID] = true
		}
		if own && !r.Read[actor.ID] {
			unread++
		}
		av, bv := r.AttackView["teamBaseInfo"].(map[string]any), r.DefendView["teamBaseInfo"].(map[string]any)
		win := r.Win
		if op != "getFeaturedReport" && team == r.Defend {
			win = !win
		}
		rows = append(rows, map[string]any{"time": r.Time, "win": win, "atkTeamId": r.Attack, "defTeamId": r.Defend, "atkTeamName": av["teamName"], "defTeamName": bv["teamName"], "reportIds": r.IDs, "unread": !r.Read[actor.ID], "featuredType": int64(1), "atkMemberIdList": av["attackOrderList"], "defMemberIdList": bv["defendOrderList"], "atkTotalPower": skyReportPower(av), "defTotalPower": skyReportPower(bv)})
	}
	if op == "markBattleReportRead" {
		return map[string]any{"unreadCount": unread}, writePrivate(shared, key, v)
	}
	if op == "getFeaturedReport" {
		return map[string]any{"peakList": rows, "evenList": []any{}, "upsetList": []any{}}, nil
	}
	return map[string]any{"reportList": rows, "unreadCount": unread, "timeId": session, "zoneId": 1}, nil
}
func skyReportPower(view map[string]any) int64 {
	var n int64
	raw, _ := json.Marshal(view["members"])
	var members []SkyBattleMember
	_ = json.Unmarshal(raw, &members)
	for _, m := range members {
		n += m.FormationPower
	}
	return n
}

type SkyBattleFightNotice struct {
	Engine                                *Engine
	World                                 string
	Recipient, Period, Room, Stamp, Floor int64
	Subject, PreviousFloor, SyncKind      int64
}

func (n *SkyBattleFightNotice) SharedAccount() string { return n.World }
func (n *SkyBattleFightNotice) Refresh(shared *storage.Role) (int, any, error) {
	p, err := n.Engine.skyBattlePresence(shared)
	if err != nil {
		return 0, nil, err
	}
	v := p.Players[n.Recipient]
	if p.Period != n.Period || v == nil || v.Room != n.Room || n.Engine.skyBattleNowMS()-v.LastSeen > 30000 {
		return 0, nil, nil
	}
	state, err := n.Engine.skyBattleCombat(shared)
	if err != nil {
		return 0, nil, err
	}

	if n.SyncKind > 0 {
		book, er := readPrivate[*SkyBattleRoomBook](shared, n.Engine.skyBattleStateKey(skyBattleRoomKey))
		if er != nil {
			return 0, nil, er
		}
		if book == nil {
			return 0, nil, nil
		}
		for _, room := range book.Rooms {
			if room.ID != n.Room {
				continue
			}
			for index, entry := range room.Teams {
				if entry.Team.ID != n.Subject {
					continue
				}
				if n.SyncKind == 2 {
					if entry.Floor == n.PreviousFloor {
						return 0, nil, nil
					}
					return 2760125, map[string]any{"activityId": 805, "floor": n.PreviousFloor, "syncType": 2, "removeTeamId": n.Subject}, nil
				}
				w, er := n.Engine.skyBattleTeams(shared)
				if er != nil {
					return 0, nil, er
				}
				team := w.Teams[n.Subject]
				if team == nil {
					return 0, nil, nil
				}
				position, er := n.Engine.skyBattleRoomPosition(shared, team.ID, index)
				if er != nil {
					return 0, nil, er
				}
				view, er := n.Engine.skyBattleCombatView(shared, team, entry, skyBattleRoomRanks(&room)[team.ID], position)
				if er != nil {
					return 0, nil, er
				}
				return 2760125, map[string]any{"activityId": 805, "floor": entry.Floor, "syncType": 1, "newTeam": view}, nil
			}
		}
		return 0, nil, nil
	}
	if n.Floor > 0 {
		book, er := readPrivate[*SkyBattleRoomBook](shared, n.Engine.skyBattleStateKey(skyBattleRoomKey))
		if er != nil {
			return 0, nil, er
		}
		if book != nil {
			for _, r := range book.Rooms {
				if r.ID == n.Room {
					for _, t := range r.Teams {
						if t.Team.ID == v.Target {
							return 2760126, map[string]any{"activityId": 805, "floor": t.Floor}, nil
						}
					}
				}
			}
		}
		return 0, nil, nil
	}
	for _, r := range state.Reports {
		if r.Time == n.Stamp {
			return 2760121, map[string]any{"activityId": 805, "roomId": r.Room, "time": r.Time, "win": r.Win, "reportIds": r.IDs, "attackTeam": r.AttackView, "defendTeam": r.DefendView, "auto": false}, nil
		}
	}
	return 0, nil, nil
}
func (e *Engine) SkyBattleCombatPeriod(shared *storage.Role) (int64, error) {
	v, err := e.skyBattleCombat(shared)
	if err != nil {
		return 0, err
	}
	return v.Period, nil
}
func (e *Engine) SkyBattleCombatRecipient(shared *storage.Role, account string) (int64, error) {
	p, err := e.skyBattlePresence(shared)
	if err != nil {
		return 0, err
	}
	for id, v := range p.Players {
		if v.Account == account {
			return id, nil
		}
	}
	return 0, nil
}
