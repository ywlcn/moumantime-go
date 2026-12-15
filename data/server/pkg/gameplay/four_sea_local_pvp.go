package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Local rule: every fourth paid exploration can discover a live non-team player.
// The encounter is bound to the target's current life; shots share the native 60s cooldown.
func (e *Engine) fourSeaEncounter(actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState, roles map[string]*storage.Role) error {
	ids := []int64{}
	for id, u := range teams.Users {
		if id != actor.ID && u.Server == Get(actor, 1061) && (u.Team == 0 || u.Team != teams.Users[actor.ID].Team) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		u := teams.Users[id]
		target := roles[u.Account]
		if target == nil || target.ID != id || target.Account != u.Account {
			continue
		}
		other, err := readPrivate[*fourSeaLocalUser](target, "fourSea:local:866")
		if err != nil {
			return err
		}
		if other == nil || other.Begin != p.Begin || !other.Active || other.Blood <= 0 || other.Region != p.Region || Get(target, 1061) != Get(actor, 1061) || Get(target, Key(2004, 2066)) == 0 {
			continue
		}
		p.Event.EventID = p.Region*100 + 2
		p.Event.Target = nil
		p.Event.TargetID = id
		p.Event.TargetLife = other.Life
		p.Event.Player = map[string]any{"userId": id, "blood": other.Blood, "totalBlood": other.Total, "boatId": u.Boat, "fightValue": other.Attack}
		break
	}
	return nil
}

func (e *Engine) fourSeaAttack(world, actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState, roles map[string]*storage.Role) (any, error) {
	ev := p.Event
	u := teams.Users[ev.TargetID]
	if ev.LastAttack > 0 && e.Sec()*1000 < ev.LastAttack+60000 {
		return nil, Deny("fourSea attack cooldown")
	}
	if !p.Active || u == nil || (u.Team > 0 && u.Team == teams.Users[actor.ID].Team) || u.Server != Get(actor, 1061) {
		return nil, Deny("fourSea target unavailable")
	}
	target := roles[u.Account]
	if target == nil {
		return nil, ErrUnionParticipants
	}
	if target.ID != ev.TargetID || target.Account != u.Account {
		return nil, Deny("fourSea target identity changed")
	}
	other, err := readPrivate[*fourSeaLocalUser](target, "fourSea:local:866")
	if err != nil {
		return nil, err
	}
	if other == nil || other.Begin != p.Begin || !other.Active || other.Blood <= 0 || other.Region != p.Region || other.Life != ev.TargetLife || Get(target, 1061) != Get(actor, 1061) || Get(target, Key(2004, 2066)) == 0 {
		return nil, Deny("fourSea encounter expired")
	}
	damage := min(other.Blood, p.Attack)
	if damage <= 0 {
		return nil, Deny("fourSea damage unavailable")
	}
	other.Blood -= damage
	other.HitSequence++
	ev.LastAttack = e.Sec() * 1000
	ev.AttackStatus = true
	ev.Player["blood"] = other.Blood
	award := NewAward()
	killed := other.Blood == 0
	oldWins := other.WinCount
	iceSoul := int64(0)
	if killed {
		p.WinCount++
		other.WinCount = 0
		other.ReviveAt = e.Sec() + 60
		other.Region = max(int64(1), other.Region-1)
		points := fourSeaPoints(e, other.Region)
		if len(points) == 0 {
			return nil, Deny("fourSea return map unavailable")
		}
		other.Point = points[0].N("tid")
		other.Event = nil
		other.Sign = nil
		iceSoul = min(int64(1), max(int64(0), Get(target, Key(13005, 125007))))
		if iceSoul > 0 {
			if err = Spend(target, 125007, iceSoul); err != nil {
				return nil, err
			}
			if err = e.Grant(actor, award, 125007, iceSoul); err != nil {
				return nil, err
			}
		}
		if err = e.Grant(actor, award, 125011, 1); err != nil {
			return nil, err
		}
		p.Score++
	}
	social, err := e.fourSeaSocial(world, p.Begin)
	if err != nil {
		return nil, err
	}
	record := map[string]any{"createTime": e.Sec() * 1000, "type": int64(2), "attackType": int64(1), "playerInfo": actor.ID, "enemyPlayer": target.ID, "remainBlood": other.Blood, "damage": damage, "rewards": award, "monsterBallList": []any{}}
	p.Combat = append(p.Combat, record)
	if len(p.Combat) > 100 {
		p.Combat = p.Combat[len(p.Combat)-100:]
	}
	if killed {
		social.Battles = append(social.Battles, record)
		p.Logs = append(p.Logs, map[string]any{"type": int64(1), "createTime": e.Sec() * 1000, "battlegroundItem": record})
	}
	if len(social.Battles) > 100 {
		social.Battles = social.Battles[len(social.Battles)-100:]
	}
	other.Logs = append(other.Logs, map[string]any{"type": int64(2), "createTime": e.Sec() * 1000, "defendItem": map[string]any{"enemyPlayer": actor.ID, "damage": damage, "dieFlag": killed, "attackType": int64(1), "iceSoul": iceSoul, "monsterBallList": []any{}}})
	if len(p.Logs) > 100 {
		p.Logs = p.Logs[len(p.Logs)-100:]
	}
	if len(other.Logs) > 100 {
		other.Logs = other.Logs[len(other.Logs)-100:]
	}
	if killed && (p.WinCount%5 == 0 || oldWins >= 5) {
		social.NoticeSequence++
		targetWins := int64(0)
		if oldWins >= 5 {
			targetWins = oldWins
		}
		social.Notices = append(social.Notices, fourSeaMarquee{Sequence: social.NoticeSequence, Server: Get(actor, 1061), Region: p.Region, Data: map[string]any{"attackerServerId": Get(actor, 1061), "targetServerId": Get(target, 1061), "attackerName": actor.Attributes["7001"], "targetName": target.Attributes["7001"], "winCount": p.WinCount, "targetWinCount": targetWins, "iceSoul": iceSoul}})
		if len(social.Notices) > 100 {
			social.Notices = social.Notices[len(social.Notices)-100:]
		}
	}
	if err = writePrivate(world, "fourSea:local-social:866", social); err != nil {
		return nil, err
	}
	if err = e.saveFourSeaLocal(world, target, other, teams); err != nil {
		return nil, err
	}
	for _, watcher := range roles {
		if watcher.ID == actor.ID || watcher.ID == target.ID {
			continue
		}
		member := teams.Users[watcher.ID]
		if member == nil || member.Account != watcher.Account {
			continue
		}
		watch, er := readPrivate[*fourSeaLocalUser](watcher, "fourSea:local:866")
		if er != nil {
			return nil, er
		}
		if watch == nil || watch.Begin != p.Begin || watch.Event == nil || watch.Event.TargetID != target.ID || watch.Event.TargetLife != other.Life {
			continue
		}
		if killed {
			watch.Event = nil
			watch.Sign = nil
		} else {
			watch.Event.Player["blood"] = other.Blood
		}
		if er = e.saveFourSeaLocal(world, watcher, watch, teams); er != nil {
			return nil, er
		}
	}
	if killed {
		p.Event = nil
		p.Sign = nil
	}
	gained := int64(0)
	if killed {
		gained = 1
	}
	return map[string]any{"rewards": award, "blood": other.Blood, "damage": damage, "integral": gained, "monsterBallList": []any{}, "topKillInfoList": []any{}}, nil
}
