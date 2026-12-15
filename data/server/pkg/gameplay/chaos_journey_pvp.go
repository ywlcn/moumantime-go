package gameplay

import (
	"fmt"
	"maps"
	"math"
	"shiguang/pkg/storage"
	"sort"
)

type ChaosJourneyPVPBattle struct {
	Target, Created, Damage int64
	Won                     bool
}

// Local encounter rule: every fourth paid discovery may meet a real, present
// enemy in the same server, frozen group and region. One discovery permits one
// attack. Damage is current formation power; kills grant the published one jade
// and one score. No inventory/buff theft is simulated.
func (e *Engine) chaosPVPHealth(actor *storage.Role, s *ChaosJourneyExploreState) error {
	if s.MaxHP == 0 {
		team, err := e.FormationBattleTeam(actor, 1)
		if err != nil {
			return err
		}
		for _, g := range team.Giants {
			if g.MaxHP < 0 || s.MaxHP > math.MaxInt64-g.MaxHP {
				return fmt.Errorf("chaos health overflow")
			}
			s.MaxHP += g.MaxHP
		}
		s.HP = s.MaxHP
		s.Life = 1
	}
	if s.HP < 0 || s.HP > s.MaxHP {
		return fmt.Errorf("invalid chaos health")
	}
	if s.HP == 0 && s.MaxHP > 0 && e.Sec() >= s.ProtectedUntil {
		s.HP = s.MaxHP
	}
	return nil
}

func (e *Engine) chaosPVPGroup(world, actor *storage.Role) (int64, error) {
	b, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return 0, err
	}
	p, _, _ := e.activityPeriod()
	if b == nil || b.Period != p {
		return 0, nil
	}
	u, err := ReadUnions(world)
	if err != nil {
		return 0, err
	}
	g := u.ForRole(actor.ID)
	if g != nil && g.ID == Get(actor, 1052) && g.Members[actor.ID].Account == actor.Account {
		if q := b.Guilds[g.ID]; q != nil && q.Members[actor.ID] == actor.Account {
			return q.Group, nil
		}
	}
	return 0, nil
}

// Only locates a candidate for locking. Combat rechecks both durable roles.
func (e *Engine) ChaosPVPTarget(index, actor *storage.Role, op string) (string, error) {
	p, _, _ := e.activityPeriod()
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil || s == nil || s.Period != p {
		return "", err
	}
	if op == "executeEvent" && s.Event != nil && s.Event.TargetPlayerID > 0 {
		return s.PVPAccount, nil
	}
	if op != "explore" || !s.Entered || s.Event != nil || (s.Serial+1)%4 != 0 {
		return "", nil
	}
	b, err := readPrivate[*ChaosJourneyPresence](index, chaosJourneyPresenceKey)
	if err != nil || b == nil || b.Period != p {
		return "", err
	}
	ids := []int64{}
	for id, q := range b.Players {
		if id != actor.ID && q.Account != "" && q.Server == Get(actor, 1061) && q.Region == s.Region && q.Seen+ChaosJourneyPresenceLease > e.Sec() && (q.Union == 0 || q.Union != Get(actor, 1052)) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return "", nil
	}
	return b.Players[ids[int(s.Serial/4)%len(ids)]].Account, nil
}

func (e *Engine) chaosPVPAvailable(world, index, a, b *storage.Role, sa, sb *ChaosJourneyExploreState) (bool, int64, error) {
	p, end, _ := e.activityPeriod()
	if a == nil || b == nil || a.ID == b.ID || Get(a, 1061) <= 0 || Get(a, 1061) != Get(b, 1061) || Get(b, Key(2004, 8022)) == 0 || Get(a, 1052) > 0 && Get(a, 1052) == Get(b, 1052) || sa == nil || sb == nil || sa.Period != p || sb.Period != p || !sa.Entered || !sb.Entered || sa.Region != sb.Region || e.Sec() < p+86400 || e.Sec() >= end {
		return false, 0, nil
	}
	book, err := readPrivate[*ChaosJourneyPresence](index, chaosJourneyPresenceKey)
	if err != nil {
		return false, 0, err
	}
	if book == nil || book.Period != p {
		return false, 0, nil
	}
	q := book.Players[b.ID]
	if q.Account != b.Account || q.Seen+ChaosJourneyPresenceLease <= e.Sec() {
		return false, 0, nil
	}
	if err = e.chaosPVPHealth(a, sa); err != nil {
		return false, 0, err
	}
	if err = e.chaosPVPHealth(b, sb); err != nil {
		return false, 0, err
	}
	if sa.HP <= 0 || sb.HP <= 0 || sb.ProtectedUntil > e.Sec() {
		return false, 0, nil
	}
	ga, err := e.chaosPVPGroup(world, a)
	if err != nil {
		return false, 0, err
	}
	gb, err := e.chaosPVPGroup(world, b)
	return ga == gb, ga, err
}

type ChaosJourneyPVPNotice struct {
	Account string
	Push    *ChaosJourneyPVPPush
}
type ChaosJourneyPVPPush struct {
	Engine                                                 *Engine
	World                                                  string
	Period, Server, Group, Region, Recipient, HitSeq, Life int64
	Kind                                                   int
	Data                                                   map[string]any
}

// Called at dequeue with the current recipient and the shared world. Old hit
// snapshots never overwrite a later attack, death, region change or reconnect.
func (p *ChaosJourneyPVPPush) Refresh(world, actor *storage.Role) (int, any, error) {
	period, end, _ := p.Engine.activityPeriod()
	if world.Account != p.World || actor.ID != p.Recipient || Get(actor, 1061) != p.Server || period != p.Period || p.Engine.Sec() >= end {
		return 0, nil, nil
	}
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return 0, nil, err
	}
	if s == nil || s.Period != period || !s.Entered {
		return 0, nil, nil
	}
	g, err := p.Engine.chaosPVPGroup(world, actor)
	if err != nil {
		return 0, nil, err
	}
	if g != p.Group {
		return 0, nil, nil
	}
	if p.Kind == 2700070 {
		if s.HitSeq != p.HitSeq || s.Life != p.Life || s.Region != p.Region {
			return 0, nil, nil
		}
		if killed, _ := p.Data["killed"].(bool); killed && (s.HP != 0 || p.Engine.Sec() >= s.ProtectedUntil) {
			return 0, nil, nil
		}
		// Rebuild on a copy; refresh must not mutate the persisted role.
		copyRole := *actor
		copyRole.Data = maps.Clone(actor.Data)
		copyRole.Attributes = maps.Clone(actor.Attributes)
		copyRole.State = maps.Clone(actor.State)
		v, err := p.Engine.ChaosJourneyExplore(&copyRole, "enter", 818, 0, 0, 0)
		if err != nil {
			return 0, nil, err
		}
		out := map[string]any{}
		for k, v := range p.Data {
			out[k] = v
		}
		out["playerInfo"] = v.(map[string]any)["playerInfo"]
		return p.Kind, out, nil
	}
	if p.Kind != 2700071 || s.Region != p.Region {
		return 0, nil, nil
	}
	return p.Kind, p.Data, nil
}

func (e *Engine) ChaosExplorePVP(world, index, actor, target *storage.Role, op string, activity, count, wonder, energy int64) (any, []ChaosJourneyPVPNotice, error) {
	sa, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, nil, err
	}
	if op == "executeEvent" && sa != nil && sa.Event != nil && sa.Event.TargetPlayerID > 0 {
		if activity != 818 || energy != 1 || Get(actor, Key(2004, 8022)) == 0 || target == nil || target.Account != sa.PVPAccount || target.ID != sa.Event.TargetPlayerID {
			return nil, nil, Deny("chaos pvp target changed")
		}
		sb, err := readPrivate[*ChaosJourneyExploreState](target, chaosJourneyStateKey)
		if err != nil {
			return nil, nil, err
		}
		ok, group, err := e.chaosPVPAvailable(world, index, actor, target, sa, sb)
		if err != nil {
			return nil, nil, err
		}
		if !ok || sb.Life != sa.PVPLife {
			return nil, nil, Deny("chaos pvp encounter expired; skip it")
		}
		if sa.LastPVPAttack > 0 && e.Sec()*1000 < sa.LastPVPAttack+1000 {
			return nil, nil, Deny("chaos pvp attack cooldown")
		}
		if sb.HitSeq >= 9007199254740991 || sa.Streak >= 9007199254740991 || sb.Deaths >= 9007199254740991 {
			return nil, nil, fmt.Errorf("chaos pvp history overflow")
		}
		power, err := e.chaosPVEPower(actor)
		if err != nil {
			return nil, nil, err
		}
		hit := min(power, sb.HP)
		sa.LastPVPAttack = e.Sec() * 1000
		sb.HP -= hit
		sb.HitSeq++
		killed := sb.HP == 0
		region := sa.Region
		victimStreak := sb.Streak
		award := NewAward()
		if killed {
			if sa.Score >= 9007199254740991 || sa.Kills >= 9007199254740991 || sb.Life >= 9007199254740991 {
				return nil, nil, fmt.Errorf("chaos pvp counter overflow")
			}
			sa.Score++
			sa.Kills++
			sa.Streak++
			sb.Streak = 0
			sb.Deaths++
			sb.Life++
			sb.Region = max(int64(1), sb.Region-1)
			sb.Event = nil
			sb.PVPAccount = ""
			sb.ProtectedUntil = e.Sec() + 60
			if err = e.Grant(actor, award, 101000, 1); err != nil {
				return nil, nil, err
			}
		}
		eventID := sa.Event.ID
		sa.Event = nil
		sa.PVPAccount = ""
		// Native type1 PVP logs claim stolen buffs and dereference their item.
		// Keep our non-theft attack ledger private rather than fabricate that log.
		sa.Battles = append(sa.Battles, ChaosJourneyPVPBattle{target.ID, e.Sec() * 1000, hit, killed})
		sb.Logs = append(sb.Logs, ChaosJourneyExploreLog{Created: e.Sec() * 1000, Event: eventID, Type: 2, Attacker: actor.ID, Damage: fmt.Sprint(hit), Defeated: killed})
		if len(sa.Battles) > 100 {
			sa.Battles = sa.Battles[len(sa.Battles)-100:]
		}
		if len(sb.Logs) > 100 {
			sb.Logs = sb.Logs[len(sb.Logs)-100:]
		}
		if err = writePrivate(actor, chaosJourneyStateKey, sa); err != nil {
			return nil, nil, err
		}
		if err = writePrivate(target, chaosJourneyStateKey, sb); err != nil {
			return nil, nil, err
		}
		out, err := e.ChaosExploreWithHelp(world, actor, "enter", 818, 0, 0, 0)
		if err != nil {
			return nil, nil, err
		}
		victim, err := e.ChaosJourneyExplore(target, "enter", 818, 0, 0, 0)
		if err != nil {
			return nil, nil, err
		}
		if err = e.ChaosJourneyProjectPresence(index, target, victim); err != nil {
			return nil, nil, err
		}
		v := out.(map[string]any)
		v["eventType"] = int64(3)
		v["win"] = killed
		v["damage"] = fmt.Sprint(hit)
		v["targetCurHp"] = fmt.Sprint(sb.HP)
		v["targetMaxHp"] = fmt.Sprint(sb.MaxHP)
		v["awardData"] = award
		notices := []ChaosJourneyPVPNotice{{target.Account, &ChaosJourneyPVPPush{Engine: e, World: world.Account, Period: sa.Period, Server: Get(actor, 1061), Group: group, Recipient: target.ID, HitSeq: sb.HitSeq, Life: sb.Life, Region: sb.Region, Kind: 2700070, Data: map[string]any{"playerInfo": victim.(map[string]any)["playerInfo"], "killed": killed, "attackerId": actor.ID, "buffId": int64(0), "buffNum": int64(0)}}}}
		if killed {
			book, err := readPrivate[*ChaosJourneyPresence](index, chaosJourneyPresenceKey)
			if err != nil {
				return nil, nil, err
			}
			for id, q := range book.Players {
				if q.Account != "" && q.Server == Get(actor, 1061) && q.Region == region && q.Seen+ChaosJourneyPresenceLease > e.Sec() {
					notices = append(notices, ChaosJourneyPVPNotice{q.Account, &ChaosJourneyPVPPush{Engine: e, World: world.Account, Period: sa.Period, Server: Get(actor, 1061), Group: group, Region: region, Recipient: id, Kind: 2700071, Data: map[string]any{"attackerPlayerId": actor.ID, "targetPlayerId": target.ID, "regionId": region, "victimKillStreak": victimStreak, "winnerKillStreak": sa.Streak}}})
				}
			}
		}
		return out, notices, nil
	}
	out, err := e.ChaosExploreWithHelp(world, actor, op, activity, count, wonder, energy)
	if err != nil {
		return nil, nil, err
	}
	if op != "explore" || target == nil {
		return out, nil, nil
	}
	sa, err = readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, nil, err
	}
	sb, err := readPrivate[*ChaosJourneyExploreState](target, chaosJourneyStateKey)
	if err != nil {
		return nil, nil, err
	}
	if sa.Serial%4 != 0 {
		return out, nil, nil
	}
	ok, _, err := e.chaosPVPAvailable(world, index, actor, target, sa, sb)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return out, nil, nil
	}
	sa.Event = &ChaosJourneyExploreEvent{ID: 200 + sa.Region, Discovered: sa.LastDiscover, TargetPlayerID: target.ID, CurHP: fmt.Sprint(sb.HP), MaxHP: fmt.Sprint(sb.MaxHP), GiantSkinList: []int64{}}
	sa.PVPAccount = target.Account
	sa.PVPLife = sb.Life
	if err = writePrivate(actor, chaosJourneyStateKey, sa); err != nil {
		return nil, nil, err
	}
	if err = writePrivate(target, chaosJourneyStateKey, sb); err != nil {
		return nil, nil, err
	}
	out.(map[string]any)["playerInfo"].(map[string]any)["curEvent"] = sa.Event
	return out, nil, nil
}
