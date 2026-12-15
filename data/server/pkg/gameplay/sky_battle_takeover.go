package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

func (e *Engine) skyBattleControllerActive(shared *storage.Role, teamID int64) error {
	p, err := e.skyBattlePresence(shared)
	if err != nil {
		return err
	}
	p.ControllerSeen[teamID] = e.Sec() * 1000
	return writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), p)
}

func (e *Engine) SkyBattleTakeoverCommand(shared, actor *storage.Role, op string, args gameconfig.Row) (any, *SkyBattleTeamChange, error) {
	if op != "takeoverController" || args.N("activityId") != SkyBattleActivityID || Get(actor, Key(2004, 8029)) == 0 || !e.skyBattleFightWindow() {
		return nil, nil, Deny("sky battle takeover unavailable")
	}
	w, err := e.skyBattleTeams(shared)
	if err != nil {
		return nil, nil, err
	}
	team := w.Teams[w.Membership[actor.ID]]
	if team == nil || skyBattleFindMember(team, actor.ID) < 0 || team.Controller == actor.ID {
		return nil, nil, Deny("sky battle different controller required")
	}
	p, err := e.skyBattlePresence(shared)
	if err != nil {
		return nil, nil, err
	}
	visit := p.Players[actor.ID]
	if visit == nil || visit.Spectating || visit.Team != team.ID || visit.Target != team.ID {
		return nil, nil, Deny("sky battle playing room required")
	}
	book, err := readPrivate[*SkyBattleRoomBook](shared, e.skyBattleStateKey(skyBattleRoomKey))
	if err != nil {
		return nil, nil, err
	}
	assigned := false
	if book != nil {
		for _, room := range book.Rooms {
			if room.ID == visit.Room {
				for _, row := range room.Teams {
					if row.Team.ID == team.ID {
						assigned = true
					}
				}
			}
		}
	}
	if !assigned {
		return nil, nil, Deny("sky battle room assignment missing")
	}
	limit := e.Config.Constants.N("SKY_BATTLE_TAKE_OVER_TIME") * 60000
	last := p.ControllerSeen[team.ID]
	now := e.Sec() * 1000
	if limit <= 0 || last <= 0 || now-last <= limit {
		return nil, nil, Deny("sky battle controller still active")
	}
	team.Controller = actor.ID
	visit.LastSeen = now
	p.ControllerSeen[team.ID] = now
	if err = writePrivate(shared, skyBattleTeamKey, w); err != nil {
		return nil, nil, err
	}
	if err = writePrivate(shared, e.skyBattleStateKey(skyBattlePresenceKey), p); err != nil {
		return nil, nil, err
	}
	change := &SkyBattleTeamChange{Type: 8, Target: actor.ID, Operator: actor.ID, Accounts: map[int64]string{}}
	for _, m := range team.Members {
		change.Accounts[m.PlayerID] = m.Account
	}
	return true, change, nil
}
