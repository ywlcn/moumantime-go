package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

const FourSeaLocalWorld = "\x00system/fourSea/teams/866"

func (e *Engine) FourSeaLocalPlayerData(actor, world *storage.Role) (string, error) {
	p, err := readPrivate[*fourSeaLocalUser](actor, "fourSea:local:866")
	if err != nil {
		return "", err
	}
	if p == nil {
		return "", Deny("fourSea player unavailable")
	}
	teams, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(e.fourSeaLocalView(actor, p, &teams))
	return string(raw), err
}

type fourSeaLocalEvent struct {
	Multiple             int64            `json:"useCnt" msgpack:"useCnt"`
	ID                   int64            `json:"id" msgpack:"id"`
	EventID              int64            `json:"eventId" msgpack:"eventId"`
	Point                int64            `json:"pointId" msgpack:"pointId"`
	Region               int64            `json:"regionId" msgpack:"regionId"`
	AttackStatus         bool             `json:"attackStatus" msgpack:"attackStatus"`
	LastAttack           int64            `json:"lastAttackTime" msgpack:"lastAttackTime"`
	Target               *fourSeaLocalNPC `json:"targetNpc" msgpack:"targetNpc"`
	Player               map[string]any   `json:"targetPlayer,omitempty" msgpack:"targetPlayer,omitempty"`
	TargetID, TargetLife int64
}
type fourSeaLocalNPC struct {
	Monster int64 `json:"monsterId" msgpack:"monsterId"`
	Blood   int64 `json:"blood" msgpack:"blood"`
	Total   int64 `json:"totalBlood" msgpack:"totalBlood"`
}
type fourSeaLocalUser struct {
	Combat                                                            []map[string]any
	Life, HitSequence, WinCount                                       int64
	ReviveAt                                                          int64
	HelpDay, HelpLeft, LastHelp                                       int64
	Begin, Step, Region, Point, Blood, Total, Attack, Score, EnergyAt int64
	Active                                                            bool
	Event                                                             *fourSeaLocalEvent
	Sign                                                              *fourSeaLocalEvent
	Cities                                                            map[int64]bool
	Logs                                                              []map[string]any
}

func fourSeaPoints(e *Engine, region int64) []gameconfig.Row {
	rows := []gameconfig.Row{}
	for _, r := range e.Config.Tables["FourSeaPoint"] {
		if r.N("area_id") == region {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].N("tid") < rows[j].N("tid") })
	return rows
}
func (e *Engine) ensureFourSeaLocal(world, boats, actor *storage.Role) (*fourSeaLocalUser, *FourSeaTeamState, error) {
	begin, end, _ := e.activityPeriod()
	if Get(actor, Key(2004, 2066)) == 0 || e.Sec() >= end {
		return nil, nil, Deny("fourSea unavailable")
	}
	p, err := readPrivate[*fourSeaLocalUser](actor, "fourSea:local:866")
	if err != nil {
		return nil, nil, err
	}
	if p == nil || p.Begin != begin {
		points := fourSeaPoints(e, 1)
		if len(points) == 0 {
			return nil, nil, Deny("fourSea map unavailable")
		}
		power := min(int64(1000000000), max(int64(100), Get(actor, 62099)))
		p = &fourSeaLocalUser{Begin: begin, Region: 1, Point: points[0].N("tid"), Blood: 1000, Total: 1000, Attack: power, EnergyAt: e.Sec(), Cities: map[int64]bool{}, Logs: []map[string]any{}}
		for _, point := range points {
			if point.B("is_init_city") {
				p.Cities[point.N("tid")] = true
			}
		}
		actor.Set(Key(13005, 125010), 30)
		actor.Set(Key(11125, 1), 0)
		actor.Set(Key(11125, 2), 0)
		if err = writePrivate(actor, "fourSea:boats:866", FourSeaBoatProgress{Begin: begin, Current: 1, Unlocked: map[int64]bool{1: true}}); err != nil {
			return nil, nil, err
		}
	}
	// Item125010 explicitly defines a 900-second/30-point regeneration pool.
	e.fourSeaRecoverEnergy(actor, p)
	if p.Blood <= 0 && p.ReviveAt > 0 && e.Sec() >= p.ReviveAt {
		p.Blood = p.Total
		p.ReviveAt = 0
		p.Life++
	}
	rules, err := readPrivate[FourSeaTeamRules](world, "fourSea:team-rules:866")
	if err != nil {
		return nil, nil, err
	}
	if rules.Begin != begin {
		rules = FourSeaTeamRules{Begin: begin, TeamEnd: end, End: end, NameLimit: 12, CreateItem: 101000, CreateCount: 0, ApplyLimit: 20, UserApplyLimit: 5, JoinCD: 60, PageSize: 20, Servers: map[int64]bool{}, CrossServer: false}
	}
	if rules.Servers == nil {
		rules.Servers = map[int64]bool{}
	}
	rules.Servers[Get(actor, 1061)] = true
	if err = writePrivate(world, "fourSea:team-rules:866", rules); err != nil {
		return nil, nil, err
	}
	boatRules := FourSeaBoatRules{Begin: begin, End: end, Boats: map[int64]FourSeaBoatRule{}}
	for _, row := range e.Config.Tables["FourSeaBoat"] {
		id := row.N("tid")
		boatRules.Boats[id] = FourSeaBoatRule{Type: id, UnlockScore: max(0, id-1) * 100}
	}
	if len(boatRules.Boats) == 0 {
		return nil, nil, Deny("fourSea boats unavailable")
	}
	if err = writePrivate(boats, "fourSea:boat-rules:866", boatRules); err != nil {
		return nil, nil, err
	}
	teams, err := readPrivate[FourSeaTeamState](world, FourSeaTeamKey)
	if err != nil {
		return nil, nil, err
	}
	if teams.Begin != begin {
		teams = FourSeaTeamState{Begin: begin, Next: begin * 1000, Users: map[int64]*FourSeaTeamUser{}, Teams: map[int64]*FourSeaTeam{}}
	}
	if teams.Users == nil {
		teams.Users = map[int64]*FourSeaTeamUser{}
	}
	if teams.Teams == nil {
		teams.Teams = map[int64]*FourSeaTeam{}
	}
	if teams.Users[actor.ID] == nil {
		teams.Users[actor.ID] = &FourSeaTeamUser{Account: actor.Account, Server: Get(actor, 1061), Power: p.Attack, Boat: 1}
	}
	if teams.Users[actor.ID].Account != actor.Account {
		return nil, nil, Deny("fourSea identity mismatch")
	}
	return p, &teams, nil
}
func (e *Engine) fourSeaLocalView(actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState) map[string]any {
	user := fourSeaTeamUserView(teams, actor.ID)
	u := teams.Users[actor.ID]
	event := p.Event
	if event == nil {
		event = &fourSeaLocalEvent{}
	}
	user["regionId"] = p.Region
	user["blood"] = p.Blood
	user["totalBlood"] = p.Total
	user["fightValue"] = p.Attack
	user["integral"] = p.Score
	user["eventDoingInfo"] = event
	user["signInfo"] = p.Sign
	user["teamId"] = u.Team
	user["teamInfo"] = fourSeaTeamView(teams, teams.Teams[u.Team])
	user["lastLeaveTeam"] = u.LastLeave
	user["mallInfo"] = []any{}
	applies := []int64{}
	for id, team := range teams.Teams {
		if team.Applicants[actor.ID] {
			applies = append(applies, id)
		}
	}
	sort.Slice(applies, func(i, j int) bool { return applies[i] < applies[j] })
	user["applyJoinTeamIdList"] = applies
	return user
}
func (e *Engine) saveFourSeaLocal(world, actor *storage.Role, p *fourSeaLocalUser, teams *FourSeaTeamState) error {
	u := teams.Users[actor.ID]
	u.Integral = p.Score
	u.IceSoul = p.Score
	u.Name, _ = actor.Attributes["7001"].(string)
	u.Power = p.Attack
	boat, err := readPrivate[FourSeaBoatProgress](actor, "fourSea:boats:866")
	if err != nil {
		return err
	}
	boat.Integral = p.Score
	u.Boat = boat.Current
	for key, v := range map[int64]int64{2125: 1, 5125: p.Region, 6125: p.Blood, 7125: p.Total, 8125: p.Attack, 10125: boat.Current, 13125: p.Point, 15125: u.Team} {
		actor.Set(key, v)
	}
	for point := range p.Cities {
		actor.Set(Key(14125, point), 1)
	}
	for boatID := range boat.Unlocked {
		actor.Set(Key(9125, boatID), 1)
	}
	if err = writePrivate(actor, "fourSea:boats:866", boat); err != nil {
		return err
	}
	if err = writePrivate(actor, "fourSea:local:866", p); err != nil {
		return err
	}
	if err = writePrivate(actor, "fourSea:local-view:866", e.fourSeaLocalView(actor, p, teams)); err != nil {
		return err
	}
	return writePrivate(world, FourSeaTeamKey, teams)
}
func (e *Engine) LocalFourSea(world, boats, actor *storage.Role, roles map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if args.N("activityId") != 866 {
		return nil, Deny("fourSea activity mismatch")
	}
	p, teams, err := e.ensureFourSeaLocal(world, boats, actor)
	if err != nil {
		return nil, err
	}
	var out any
	switch op {
	case "getEnemyId", "logBattleGround", "logPerson", "logMemberHelp", "logHelpAttack", "helpActionReward":
		out, err = e.localFourSeaSocial(world, actor, p, teams, roles, op, args)
		if err != nil {
			return nil, err
		}
	case "enterAct":
		p.Active = true
		out = map[string]any{"userData": e.fourSeaLocalView(actor, p, teams)}
	case "leaveAct":
		p.Active = false
		out = map[string]any{}
	case "getUserInfo":
		id := args.N("playerId")
		u := teams.Users[id]
		if u == nil {
			return nil, Deny("fourSea player unavailable")
		}
		target := roles[u.Account]
		if target == nil {
			return nil, ErrUnionParticipants
		}
		other, er := readPrivate[*fourSeaLocalUser](target, "fourSea:local:866")
		if er != nil {
			return nil, er
		}
		if other == nil || other.Begin != p.Begin {
			return nil, Deny("fourSea player has not entered")
		}
		out = map[string]any{"userData": e.fourSeaLocalView(target, other, teams)}
	case "enterRegion":
		region := args.N("region")
		kind := args.N("consumeType")
		if p.Event != nil || region != p.Region+1 || e.Config.Get("FourSeaMap", region) == nil || kind < 1 || kind > 2 {
			return nil, Deny("fourSea region unavailable")
		}
		if kind == 2 {
			count := int64(0)
			for point := range p.Cities {
				if e.Config.Get("FourSeaPoint", point).N("area_id") == p.Region {
					count++
				}
			}
			if count < 3 {
				return nil, Deny("fourSea cities not explored")
			}
		} else {
			if err = Spend(actor, 125007, p.Region*100); err != nil {
				return nil, err
			}
		}
		points := fourSeaPoints(e, region)
		if len(points) == 0 {
			return nil, Deny("fourSea region points unavailable")
		}
		p.Region = region
		p.Point = points[0].N("tid")
		out = map[string]any{}
	case "explore":
		multiple := args.N("useCnt")
		if multiple == 0 {
			multiple = 1
		} else if multiple != 3 {
			return nil, Deny("invalid fourSea multiplier")
		}
		if !p.Active || p.Event != nil || p.Blood <= 0 {
			return nil, Deny("fourSea exploration unavailable")
		}
		if err = Spend(actor, 125010, multiple); err != nil {
			return nil, err
		}
		points := fourSeaPoints(e, p.Region)
		if len(points) == 0 {
			return nil, Deny("fourSea points unavailable")
		}
		p.Step++
		// Fixed integer sequence: reproducible across reloads, no process RNG.
		seed := uint64(p.Begin/86400) ^ uint64(actor.ID)*2654435761 ^ uint64(p.Step)*2246822519
		point := points[seed%uint64(len(points))]
		p.Point = point.N("tid")
		ev := &fourSeaLocalEvent{ID: p.Step, EventID: p.Region*100 + 4, Point: p.Point, Region: p.Region, Multiple: multiple}
		monsters := []gameconfig.Row{}
		for _, row := range e.Config.Tables["FourSeaRobber"] {
			if row.N("map") == p.Region {
				monsters = append(monsters, row)
			}
		}
		sort.Slice(monsters, func(i, j int) bool { return monsters[i].N("tid") < monsters[j].N("tid") })
		if !point.B("city_flag") && p.Step%3 != 0 && len(monsters) > 0 {
			m := monsters[seed%uint64(len(monsters))]
			hp := max(100, m.N("star")*100)
			ev.EventID = 1000 + m.N("tid")
			ev.Target = &fourSeaLocalNPC{Monster: m.N("tid"), Blood: hp, Total: hp}
		}
		if p.Step%5 == 0 {
			ev.EventID = 2001 + (p.Step/5)%2
			ev.Target = nil
		}
		p.Event = ev
		if p.Step%4 == 0 {
			if err = e.fourSeaEncounter(actor, p, teams, roles); err != nil {
				return nil, err
			}
		}
		out = map[string]any{"eventDoingInfo": ev}
	case "playerActionExplore":
		if p.Event == nil {
			return nil, Deny("fourSea event unavailable")
		}
		switch args.N("action") {
		case 1:
			p.Sign = p.Event
			if err = e.fourSeaMarkHelp(world, actor, p, teams); err != nil {
				return nil, err
			}
		case 2:
			p.Event = nil
			p.Sign = nil
		default:
			return nil, Deny("invalid fourSea action")
		}
		out = map[string]any{}
	case "executeExplore":
		if p.Event == nil || p.Blood <= 0 {
			return nil, Deny("fourSea event unavailable")
		}
		if p.Event.TargetID > 0 {
			out, err = e.fourSeaAttack(world, actor, p, teams, roles)
			if err != nil {
				return nil, err
			}
			break
		}
		ev := p.Event
		multiple := max(int64(1), ev.Multiple)
		if ev.LastAttack > 0 && e.Sec()*1000 < ev.LastAttack+60000 {
			return nil, Deny("fourSea attack cooldown")
		}
		award := NewAward()
		remaining := int64(0)
		damage := int64(0)
		trade := ev.EventID == 2001 || ev.EventID == 2002
		if trade {
			item := int64(125012)
			if ev.EventID == 2002 {
				item = 125013
			}
			config := e.Config.Get("FourSeaEnvoy", item)
			if config == nil {
				return nil, Deny("fourSea trade configuration unavailable")
			}
			if err = Spend(actor, item, multiple); err != nil {
				return nil, err
			}
			if err = e.Grant(actor, award, config.N("item"), multiple); err != nil {
				return nil, err
			}
		}
		if ev.Target != nil {
			ev.AttackStatus = true
			ev.LastAttack = e.Sec() * 1000
			damage = min(ev.Target.Blood, p.Attack)
			ev.Target.Blood = max(0, ev.Target.Blood-p.Attack)
			remaining = ev.Target.Blood
			if remaining > 0 {
				p.Blood = max(0, p.Blood-max(1, e.Config.Get("FourSeaRobber", ev.Target.Monster).N("star"))*10)
				if p.Blood == 0 {
					p.ReviveAt = e.Sec() + 60
				}
			}
		}
		gained := int64(0)
		if remaining == 0 {
			gained = 10 * p.Region * multiple
			for _, pair := range [][2]int64{{100000, 100 * p.Region * multiple}, {125007, gained}, {125011, gained}} {
				if err = e.Grant(actor, award, pair[0], pair[1]); err != nil {
					return nil, err
				}
			}
			p.Score += gained
			if !trade && ev.Target == nil {
				item := int64(125012)
				if p.Step%2 == 0 {
					item = 125013
				}
				if err = e.Grant(actor, award, item, multiple); err != nil {
					return nil, err
				}
				actor.Set(Key(11125, 1), Get(actor, Key(11125, 1))+multiple)
				actor.Set(Key(11125, 2), Get(actor, Key(11125, 2))+multiple)
			}
			if e.Config.Get("FourSeaPoint", ev.Point).N("city") > 0 {
				p.Cities[ev.Point] = true
			}
			p.Event = nil
			p.Sign = nil
			if err = e.fourSeaRecord(world, actor, p, ev, award, 0); err != nil {
				return nil, err
			}
		}
		out = map[string]any{"rewards": award, "blood": remaining, "damage": damage, "integral": gained, "monsterBallList": []any{}, "topKillInfoList": []any{}}
	case "playerOpenBox":
		box, count := args.N("boxId"), args.N("count")
		if count < 1 || count > 100 {
			return nil, Deny("invalid fourSea trade count")
		}
		// The native merchant buttons send their trade type (1/2), not an
		// inventory box ID. Discovery counters and envoy stock are separate:
		// buying an envoy never creates a discovered merchant opportunity.
		if box == 1 || box == 2 {
			available := Get(actor, Key(11125, box))
			item := int64(125011) + box
			config := e.Config.Get("FourSeaEnvoy", item)
			if available < count || config == nil || config.N("item") <= 0 {
				return nil, Deny("fourSea merchant unavailable")
			}
			if err = Spend(actor, item, count); err != nil {
				return nil, err
			}
			award := NewAward()
			if err = e.Grant(actor, award, config.N("item"), count); err != nil {
				return nil, err
			}
			actor.Set(Key(11125, box), available-count)
			out = map[string]any{"rewards": award}
			break
		}
		known := false
		for _, row := range e.Config.Tables["FourSeaEnvoy"] {
			if row.N("item") == box {
				known = true
			}
		}
		if !known || count < 1 || count > 100 {
			return nil, Deny("fourSea box unavailable")
		}
		if err = Spend(actor, box, count); err != nil {
			return nil, err
		}
		award := NewAward()
		if err = e.Grant(actor, award, 100000, count*100); err != nil {
			return nil, err
		}
		out = map[string]any{"rewards": award}
	default:
		return nil, Deny(fmt.Sprintf("unsupported local fourSea operation %s", op))
	}
	if err = e.saveFourSeaLocal(world, actor, p, teams); err != nil {
		return nil, err
	}
	return out, nil
}
