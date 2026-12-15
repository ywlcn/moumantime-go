package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type JoyLifePVPParticipant struct {
	ID, Camp, Place, JoinedMS, LastMS              int64
	Active                                         bool
	Visible                                        bool
	TransferMS                                     int64
	ReviveMS, AttackMS, HitSeq                     int64
	Kills, LifeKills                               int64
	Seizes, LifeSeizes, SeizeScore, LifeSeizeScore int64
	FailMsg                                        map[string]any
	MotionMS                                       int64
	MoveBudget                                     float64
	Position                                       map[string]any
	PlayerData                                     map[string]any
	Property                                       map[string]any
}
type JoyLifePVPRound struct {
	NoticeSequence   int64
	TimeNoticeMinute int64
	Notices          []JoyLifePVPNotice
	Ended            bool
	EndMS            int64
	EndNoticeSent    bool
	ScoreNoticeStep  map[int64]int64
	Eligible         map[int64]bool
	Round            int64
	SeizeMS          int64
	Territories      map[int64]*JoyLifePVPTerritory
	CampScore        map[int64]int64
	Members          map[int64]*JoyLifePVPParticipant
}
type JoyLifePVPBook struct {
	Period  int64
	TimerMS int64
	Rounds  map[int64]*JoyLifePVPRound
	Read    map[int64]int64
}

func joyPVPKey(server int64) string { return fmt.Sprintf("joy-life:pvp:v1:%d", server) }
func (e *Engine) joyPVPClock() (int64, int64, int64, int64) {
	start, _, _ := e.activityPeriod()
	day := (e.Sec()+8*3600)/86400*86400 - 8*3600
	return (day-start)/86400 + 1, day, day + 300, day + 86400
}
func (e *Engine) joyPVPBook(world *storage.Role, server int64) (*JoyLifePVPBook, error) {
	b, err := readPrivate[*JoyLifePVPBook](world, joyPVPKey(server))
	if err != nil {
		return nil, err
	}
	start, _, _ := e.activityPeriod()
	if b == nil || b.Period != start {
		b = &JoyLifePVPBook{Period: start, Rounds: map[int64]*JoyLifePVPRound{}}
	}
	if b.Rounds == nil {
		b.Rounds = map[int64]*JoyLifePVPRound{}
	}
	for _, r := range b.Rounds {
		for _, p := range r.Members {
			if p.Property != nil && gameconfig.Number(p.Property["attackSpeed"]) <= 0 {
				p.Property["attackSpeed"] = int64(1000)
			}
		}
	}
	return b, nil
}
func joyPVPUser(p *JoyLifePVPParticipant) map[string]any {
	return map[string]any{"userId": p.ID, "campId": p.Camp, "placeId": p.Place, "property": p.Property, "reviveTime": p.ReviveMS, "transferTime": p.TransferMS}
}
func (e *Engine) JoyLifePVPEntryCommand(world, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, []string, []string, error) {
	if args.N("activityId") != 814 || Get(actor, Key(2004, 5150)) == 0 || Get(actor, 1061) <= 0 {
		return nil, nil, nil, Deny("joy life pvp locked")
	}
	start, end, _ := e.activityPeriod()
	if e.Sec() < start || e.Sec() >= end {
		return nil, nil, nil, Deny("joy life pvp outside active period")
	}
	round, prepare, battle, finish := e.joyPVPClock()
	if op == "getPvpInfo" {
		status := int64(2)
		if e.Sec() < battle {
			status = 1
		}
		book, er := e.joyPVPBook(world, Get(actor, 1061))
		if er != nil {
			return nil, nil, nil, er
		}
		endMS := finish * 1000
		if current := book.Rounds[round]; current != nil && current.Ended {
			status = 3
			if current.EndMS > 0 {
				endMS = current.EndMS
			}
		}
		return map[string]any{"curRound": round, "status": status, "prepareTime": prepare * 1000, "startTime": battle * 1000, "endTime": endMS}, nil, nil, nil
	}
	p, err := readPrivate[*JoyLifePractice](actor, joyLifeStateKey)
	if err != nil {
		return nil, nil, nil, err
	}
	if p == nil || p.Period != start {
		return nil, nil, nil, Deny("enter joy life first")
	}
	server := Get(actor, 1061)
	b, err := e.joyPVPBook(world, server)
	if err != nil {
		return nil, nil, nil, err
	}
	r := b.Rounds[round]
	if r == nil {
		r = &JoyLifePVPRound{Round: round, Members: map[int64]*JoyLifePVPParticipant{}}
		b.Rounds[round] = r
	}
	participant := r.Members[actor.ID]
	// Leaving remains possible after loss of rank; no mount operation is needed.
	if op == "leavePvp" {
		if participant == nil || !participant.Active {
			return nil, nil, nil, Deny("not in joy life pvp")
		}
		participant.Active = false
		participant.Place = 0
		participant.LastMS = e.joyLifeNowMS()
		if err = writePrivate(world, joyPVPKey(server), b); err != nil {
			return nil, nil, nil, err
		}
		return map[string]any{"left": true}, nil, nil, nil
	}
	if op != "enterPvp" && op != "getPlaceInfo" {
		return nil, nil, nil, Deny("unsupported joy life pvp operation")
	}

	if r.Ended && op == "enterPvp" {
		return nil, nil, nil, Deny("pvp round ended")
	}

	joinedChanged := []string{}
	if op == "enterPvp" {
		mw, er := e.joyMountWorld(world, server)
		if er != nil {
			return nil, nil, nil, er
		}
		if mw.Members[actor.ID] == nil {
			_, joinedChanged, er = e.JoyLifeMountCommand(world, actor, roles, "enterSectMount", args)
			if er != nil {
				return nil, nil, nil, er
			}
			mw, er = e.joyMountWorld(world, server)
			if er != nil {
				return nil, nil, nil, er
			}
			mw.Members[actor.ID].Viewing = false
			if er = writePrivate(world, joyMountKey(server), mw); er != nil {
				return nil, nil, nil, er
			}
		}
	}
	office, changed, notify, err := e.JoyLifeGovernanceCommand(world, actor, roles, "getCampUserList", args)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, name := range joinedChanged {
		found := false
		for _, old := range changed {
			if old == name {
				found = true
				break
			}
		}
		if !found {
			changed = append(changed, name)
		}
	}
	mounts, err := e.joyMountWorld(world, server)
	if err != nil {
		return nil, nil, nil, err
	}
	own := mounts.Members[actor.ID]
	if own == nil || own.Rank < 1 || own.Rank > 100 {
		return nil, nil, nil, Deny("joy life pvp rank ineligible")
	}
	camp := office.(map[string]any)["camp"]
	if op == "enterPvp" {
		if participant == nil {
			if len(r.Members) >= 256 {
				return nil, nil, nil, Deny("joy life pvp population full")
			}
			prop, power := e.joyLifeProperty(p)
			prop["ability"], prop["stateId"], prop["totalHp"] = power, p.StateID, prop["hp"]
			prop["attackSpeed"] = int64(1000)
			participant = &JoyLifePVPParticipant{ID: actor.ID, Camp: own.Sect, JoinedMS: e.joyLifeNowMS(), Property: prop}
			r.Members[actor.ID] = participant
		}
		if participant.Camp != own.Sect {
			return nil, nil, nil, Deny("joy life pvp camp changed")
		}
		participant.Active = true
		participant.LastMS = e.joyLifeNowMS()
		if err = writePrivate(world, joyPVPKey(server), b); err != nil {
			return nil, nil, nil, err
		}
		return map[string]any{"able": true, "pvpUserData": joyPVPUser(participant), "camp": camp, "place": e.joyPVPRoom(r, participant.Place), "noticeList": map[string]any{"noticList": joyPVPNoticeList(r), "campNoticList": joyPVPCampNoticeList(r, participant.Camp)}, "lastAttack": participant.FailMsg}, changed, notify, nil
	}
	if participant == nil || !participant.Active {
		return nil, nil, nil, Deny("enter joy life pvp first")
	}
	list := []any{}
	for _, row := range e.Config.Tables["JoylifePvpPlace"] {
		if row.N("activity_type") != 220 {
			continue
		}
		counts := map[int64]int64{}
		for id, v := range r.Members {
			m := mounts.Members[id]
			if joyPVPVisible(v, e.joyLifeNowMS()) && v.Place == row.N("id") && m != nil && m.Rank <= 100 {
				counts[v.Camp]++
			}
		}
		members := []any{}
		for c := int64(1); c <= 4; c++ {
			if counts[c] > 0 {
				members = append(members, map[string]any{"campId": c, "num": counts[c]})
			}
		}
		owner := int64(0)
		if row.N("type") < 5 {
			owner = row.N("type")
		} else if land := r.Territories[row.N("id")]; land != nil {
			owner = land.Owner
		}
		list = append(list, map[string]any{"placeId": row.N("id"), "seizeCampId": owner, "campMember": members})
	}
	if len(list) != 18 {
		return nil, nil, nil, fmt.Errorf("joy life pvp place config unavailable")
	}
	return map[string]any{"placeList": list, "enemy": map[string]any{}, "camp": camp}, changed, notify, nil
}
