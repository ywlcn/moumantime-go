package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type fourSeaLocalHelp struct {
	Owner, Team, Region int64
	Event               *fourSeaLocalEvent
	Done, Claimed       bool
	Helpers             []int64
	Award               *Award
}
type fourSeaLocalSocial struct {
	NoticeSequence int64
	Notices        []fourSeaMarquee
	Begin          int64
	Help           map[string]*fourSeaLocalHelp
	Battles        []map[string]any
}

func (e *Engine) fourSeaSocial(world *storage.Role, begin int64) (*fourSeaLocalSocial, error) {
	s, err := readPrivate[*fourSeaLocalSocial](world, "fourSea:local-social:866")
	if err != nil {
		return nil, err
	}
	if s == nil || s.Begin != begin {
		s = &fourSeaLocalSocial{Begin: begin, Help: map[string]*fourSeaLocalHelp{}, Battles: []map[string]any{}}
	}
	return s, nil
}
func fourSeaHelpKey(id, step int64) string { return fmt.Sprintf("%d:%d", id, step) }
func (e *Engine) fourSeaRecord(world, actor *storage.Role, p *fourSeaLocalUser, event *fourSeaLocalEvent, award *Award, helper int64) error {
	s, err := e.fourSeaSocial(world, p.Begin)
	if err != nil {
		return err
	}
	kind := int64(4)
	monster := int64(0)
	if event.Target != nil {
		kind = 1
		monster = event.Target.Monster
	}
	if event.EventID == 2001 || event.EventID == 2002 {
		kind = 3
	}
	attack := int64(1)
	if helper > 0 {
		attack = 2
	}
	record := map[string]any{"createTime": e.Sec() * 1000, "type": kind, "attackType": attack, "playerInfo": actor.ID, "helpPlayerInfo": helper, "monsterId": monster, "rewards": award, "monsterBallList": []any{}}
	if helper > 0 {
		record["playerInfo"] = helper
		record["helpPlayerInfo"] = actor.ID
	}
	s.Battles = append(s.Battles, record)
	if len(s.Battles) > 100 {
		s.Battles = s.Battles[len(s.Battles)-100:]
	}
	p.Logs = append(p.Logs, map[string]any{"type": int64(1), "createTime": e.Sec() * 1000, "battlegroundItem": record})
	if len(p.Logs) > 100 {
		p.Logs = p.Logs[len(p.Logs)-100:]
	}
	return writePrivate(world, "fourSea:local-social:866", s)
}
func (e *Engine) fourSeaMarkHelp(world, actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState) error {
	if p.Event == nil || p.Event.Target == nil || teams.Users[actor.ID].Team == 0 {
		return nil
	}
	s, err := e.fourSeaSocial(world, p.Begin)
	if err != nil {
		return err
	}
	key := fourSeaHelpKey(actor.ID, p.Event.ID)
	if s.Help[key] == nil {
		s.Help[key] = &fourSeaLocalHelp{Owner: actor.ID, Team: teams.Users[actor.ID].Team, Region: p.Region, Event: p.Event, Helpers: []int64{}, Award: NewAward()}
	}
	return writePrivate(world, "fourSea:local-social:866", s)
}
func (e *Engine) localFourSeaSocial(world, actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	s, err := e.fourSeaSocial(world, p.Begin)
	if err != nil {
		return nil, err
	}
	teamID := teams.Users[actor.ID].Team
	var out any
	switch op {
	case "getEnemyId":
		ids := []int64{}
		for id, u := range teams.Users {
			if id != actor.ID && u.Server == Get(actor, 1061) && (teamID == 0 || u.Team != teamID) {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		enemy := int64(0)
		for _, id := range ids {
			u := teams.Users[id]
			other := roles[u.Account]
			if other == nil {
				continue
			}
			state, err := readPrivate[*fourSeaLocalUser](other, "fourSea:local:866")
			if err != nil {
				return nil, err
			}
			if state != nil && state.Begin == p.Begin && state.Active && state.Blood > 0 && state.Region == p.Region {
				enemy = id
				break
			}
		}
		out = map[string]any{"enemyPlayerId": enemy}
	case "logBattleGround":
		visible := []map[string]any{}
		for _, record := range s.Battles {
			u := teams.Users[gameconfig.Number(record["playerInfo"])]
			if u != nil && u.Server == Get(actor, 1061) {
				visible = append(visible, record)
			}
		}
		out = map[string]any{"item": visible}
	case "logPerson":
		out = map[string]any{"item": p.Logs}
	case "logMemberHelp":
		entries := []any{}
		keys := []string{}
		for key := range s.Help {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			h := s.Help[key]
			if teamID == 0 || h.Team != teamID || h.Claimed || (h.Done && h.Owner != actor.ID) {
				continue
			}
			event := h.Event
			if !h.Done {
				owner := teams.Users[h.Owner]
				if owner == nil || roles[owner.Account] == nil {
					continue
				}
				target, er := readPrivate[*fourSeaLocalUser](roles[owner.Account], "fourSea:local:866")
				if er != nil {
					return nil, er
				}
				if target == nil || target.Event == nil || target.Sign == nil || target.Event.ID != h.Event.ID {
					continue
				}
				event = target.Event
			}
			helpers := []string{}
			seen := map[int64]bool{}
			for _, id := range h.Helpers {
				member := teams.Users[id]
				if member == nil || seen[id] {
					continue
				}
				if role := roles[member.Account]; role != nil && role.ID == id && role.Account == member.Account {
					if name, ok := role.Attributes["7001"].(string); ok && name != "" {
						helpers = append(helpers, name)
						seen[id] = true
					}
				}
			}
			entries = append(entries, map[string]any{"id": event.ID, "discoverPlayerId": h.Owner, "discoverRegionId": h.Region, "eventId": event.EventID, "targetNpc": event.Target, "lastAttackTime": event.LastAttack, "rewards": h.Award, "monsterBallList": []any{}, "helpUsers": helpers})
		}
		left := p.HelpLeft
		if p.HelpDay != (e.Sec()+28800)/86400 {
			left = 3
		}
		out = map[string]any{"helpItem": entries, "helpCount": left}
	case "logHelpAttack":
		if !p.Active || p.Blood <= 0 {
			return nil, Deny("fourSea helper unavailable")
		}
		ownerID, id := args.N("playerId"), args.N("id")
		h := s.Help[fourSeaHelpKey(ownerID, id)]
		if h == nil || h.Done || h.Owner == actor.ID || teamID == 0 || h.Team != teamID {
			return nil, Deny("fourSea help unavailable")
		}
		member := teams.Users[ownerID]
		if member == nil || member.Team != teamID {
			return nil, Deny("fourSea help owner left team")
		}
		owner := roles[member.Account]
		if owner == nil {
			return nil, ErrUnionParticipants
		}
		target, er := readPrivate[*fourSeaLocalUser](owner, "fourSea:local:866")
		if er != nil {
			return nil, er
		}
		if target == nil || target.Begin != p.Begin || target.Event == nil || target.Sign == nil || target.Event.ID != id || target.Event.Target == nil {
			return nil, Deny("fourSea help event expired")
		}
		day := (e.Sec() + 28800) / 86400
		if p.HelpDay != day {
			p.HelpDay = day
			p.HelpLeft = 3
		}
		if p.HelpLeft <= 0 || p.LastHelp > 0 && e.Sec() < p.LastHelp+60 {
			return nil, Deny("fourSea help cooldown or count")
		}
		event := target.Event
		damage := min(p.Attack, event.Target.Blood)
		if damage <= 0 {
			return nil, Deny("fourSea target already defeated")
		}
		event.Target.Blood -= damage
		event.LastAttack = e.Sec() * 1000
		event.AttackStatus = true
		p.HelpLeft--
		p.LastHelp = e.Sec()
		p.Score += 5
		award := NewAward()
		if err = e.Grant(actor, award, 125011, 5); err != nil {
			return nil, err
		}
		h.Helpers = append(h.Helpers, actor.ID)
		h.Event = event
		if event.Target.Blood == 0 {
			multiple := max(int64(1), event.Multiple)
			h.Done = true
			h.Award = &Award{IDs: []int64{Key(13005, 100000), Key(13005, 125007), Key(13005, 125011)}, Counts: []int64{100 * h.Region * multiple, 10 * h.Region * multiple, 10 * h.Region * multiple}}
			target.Event = nil
			target.Sign = nil
		}
		if err = e.saveFourSeaLocal(world, owner, target, teams); err != nil {
			return nil, err
		}
		out = map[string]any{"damage": damage, "integral": int64(5), "blood": event.Target.Blood}
	case "helpActionReward":
		h := s.Help[fourSeaHelpKey(actor.ID, args.N("id"))]
		if h == nil || !h.Done || h.Claimed {
			return nil, Deny("fourSea help reward unavailable")
		}
		award := NewAward()
		multiple := max(int64(1), h.Event.Multiple)
		for _, pair := range [][2]int64{{100000, 100 * h.Region * multiple}, {125007, 10 * h.Region * multiple}, {125011, 10 * h.Region * multiple}} {
			if err = e.Grant(actor, award, pair[0], pair[1]); err != nil {
				return nil, err
			}
		}
		p.Score += 10 * h.Region * multiple
		h.Claimed = true
		out = map[string]any{"rewards": award}
		// Persist the claim before recording so both writes share the same ledger.
		if err = writePrivate(world, "fourSea:local-social:866", s); err != nil {
			return nil, err
		}
		helper := int64(0)
		if len(h.Helpers) > 0 {
			helper = h.Helpers[len(h.Helpers)-1]
		}
		if err = e.fourSeaRecord(world, actor, p, h.Event, award, helper); err != nil {
			return nil, err
		}
		return out, nil
	default:
		return nil, Deny("unsupported fourSea social operation")
	}
	if err = writePrivate(world, "fourSea:local-social:866", s); err != nil {
		return nil, err
	}
	return out, nil
}
