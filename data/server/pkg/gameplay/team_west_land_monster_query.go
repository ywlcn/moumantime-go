package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// TeamWestLandQueryPointMonster projects the caller's attack status for the
// existing monster card sent to the team's own chat room. It never creates a point.
func (e *Engine) TeamWestLandQueryPointMonster(world, actor *storage.Role, rules TeamWestLandMarkRules, args gameconfig.Row) (any, error) {
	if actor.ID <= 0 || actor.Account == "" || args.N("activityId") != TeamWestLandActivityID || rules.Begin <= 0 || rules.End <= rules.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand monster query unavailable")
	}
	p, err := readPrivate[TeamWestLandExploreState](world, TeamWestLandWorldKey)
	if err != nil {
		return nil, err
	}
	if p.Begin != rules.Begin {
		return nil, Deny("teamWestLand current exploration unavailable")
	}
	var team *TeamWestLandExploreTeam
	for _, candidate := range p.Teams {
		if candidate != nil && candidate.Members[actor.ID] == actor.Account {
			if team != nil {
				return nil, Deny("ambiguous teamWestLand membership")
			}
			team = candidate
		}
	}
	if team == nil || len(team.Members) > 2 || args.N("chapterId") <= 0 || team.CurrentChapter != args.N("chapterId") && team.Chapters[args.N("chapterId")] == nil || args.N("pointId") <= 0 {
		return nil, Deny("teamWestLand team or chapter mismatch")
	}
	points := team.Points
	if chapter := team.Chapters[args.N("chapterId")]; chapter != nil {
		points = chapter.Points
	}
	point := points[args.N("pointId")]
	if point == nil || point.N("pointId") != args.N("pointId") || point.N("status") < 2 {
		return nil, Deny("teamWestLand point unavailable")
	}
	raw, ok := point["monster"].(map[string]any)
	if !ok {
		return nil, Deny("teamWestLand point has no monster")
	}
	monster := gameconfig.Row(raw)
	finder, helper := monster.N("finderId"), monster.N("helperId")
	if finder <= 0 || finder != point.N("belongPlayerId") || team.Members[finder] == "" || helper < 0 || helper == finder || helper > 0 && team.Members[helper] == "" || !monster.B("marked") || monster.N("leftHp") < 0 || monster.N("maxHp") < monster.N("leftHp") {
		return nil, Deny("teamWestLand monster state unavailable")
	}
	return map[string]any{"assisted": finder == actor.ID && monster.B("finderAttacked") || helper == actor.ID, "killed": monster.B("killed")}, nil
}
