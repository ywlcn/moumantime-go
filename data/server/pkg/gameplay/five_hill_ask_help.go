package gameplay

import (
	"encoding/json"
	"shiguang/pkg/storage"
)

// A trap is installed/removed by the authoritative map/event producer. The
// request action can advertise an existing trap, but cannot create or solve it.
type FiveHillTrap struct {
	Begin int64
	Info  FiveHillFogInfo
}

// Internal queue marker. Only RefreshFiveHillHelpPush may project it to a
// native 50370104 frame; account/world metadata must not reach the client.
type FiveHillHelpPush struct {
	World     string `json:"-" msgpack:"-"`
	Begin     int64  `json:"-" msgpack:"-"`
	Team      int64  `json:"-" msgpack:"-"`
	Target    int64  `json:"-" msgpack:"-"`
	End       int64  `json:"-" msgpack:"-"`
	TrapBegin int64  `json:"-" msgpack:"-"`
}

func (e *Engine) FiveHillAskHelp(world, actor *storage.Role, activity int64) (map[string]*FiveHillHelpPush, error) {
	if _, err := e.FiveHillSocialQuery(world, actor, activity, "getFogAssistList"); err != nil {
		return nil, err
	}
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	now := e.Sec()
	if now >= p.End {
		return nil, Deny("five hill help requests closed")
	}
	trap, ok := p.Traps[actor.ID]
	if !ok || trap.Info.PlayerID != actor.ID || trap.Begin < p.Begin || trap.Begin > now || trap.Info.EndTime <= now {
		return nil, Deny("active five hill trap required")
	}
	for _, r := range p.Requests {
		if r.Info == trap.Info && r.Info.EndTime > now && (r.TrapBegin == 0 || r.TrapBegin == trap.Begin) {
			return nil, Deny("five hill help already requested")
		}
	}
	p.Requests = append(p.Requests, FiveHillHelpRequest{AskedAt: now, TrapBegin: trap.Begin, Info: trap.Info})
	probe := *world
	probe.Data = map[string]json.RawMessage{}
	for key, value := range world.Data {
		probe.Data[key] = value
	}
	if err = writePrivate(&probe, FiveHillSocialKey, p); err != nil {
		return nil, err
	}
	// Validate before mutation, including PVE appearance mapping.
	if _, err = e.FiveHillSocialQuery(&probe, actor, activity, "getFogAssistList"); err != nil {
		return nil, err
	}
	if err = writePrivate(world, FiveHillSocialKey, p); err != nil {
		return nil, err
	}
	team := p.Members[actor.ID].Team
	notices := map[string]*FiveHillHelpPush{}
	for _, id := range p.Teams[team] {
		notices[p.Members[id].Account] = &FiveHillHelpPush{World: world.Account, Begin: p.Begin, Team: team, Target: actor.ID, End: trap.Info.EndTime, TrapBegin: trap.Begin}
	}
	return notices, nil
}

func (e *Engine) RefreshFiveHillHelpPush(actor, world *storage.Role, n *FiveHillHelpPush) (any, error) {
	if n == nil || n.World != world.Account {
		return nil, nil
	}
	p, err := readPrivate[FiveHillSocial](world, FiveHillSocialKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != n.Begin || p.Members[actor.ID].Team != n.Team || p.Members[n.Target].Team != n.Team {
		return nil, nil
	}
	trap, ok := p.Traps[n.Target]
	if !ok || trap.Info.EndTime != n.End || trap.Begin != n.TrapBegin || n.End <= e.Sec() {
		return nil, nil
	}
	data, err := e.FiveHillSocialQuery(world, actor, FiveHillActivityID, "getFogAssistList")
	if IsRefusal(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, row := range data.(map[string]any)["fogInfoList"].([]FiveHillFogInfo) {
		if row.PlayerID == n.Target && row.EndTime == n.End {
			return row, nil
		}
	}
	return nil, nil
}
