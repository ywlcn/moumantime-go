package gameplay

import "shiguang/pkg/storage"

// Rebuild after commit so a delayed leave/transfer cannot undo a newer team.
type SkyBattleTeamPush struct {
	Engine    *Engine
	World     string
	Recipient int64
	Change    SkyBattleTeamChange
}

func (p *SkyBattleTeamPush) SharedAccount() string { return p.World }
func (p *SkyBattleTeamPush) Refresh(shared *storage.Role) (int, any, error) {
	w, err := p.Engine.skyBattleTeams(shared)
	if err != nil {
		return 0, nil, err
	}
	id := w.Membership[p.Recipient]
	team := w.Teams[id]
	typ := int64(6) // Original client's generic authoritative snapshot refresh.
	if team == nil && p.Change.Target == p.Recipient && (p.Change.Type == 2 || p.Change.Type == 3) {
		typ = p.Change.Type
	}
	out := map[string]any{"activityId": SkyBattleActivityID, "changeType": typ, "teamId": int64(0), "targetPlayerId": p.Change.Target, "operatorPlayerId": p.Change.Operator}
	if team != nil {
		out["teamId"] = team.ID
		out["team"] = skyBattleTeamView(team, team.Captain == p.Recipient)
	}
	return 2760124, out, nil
}
