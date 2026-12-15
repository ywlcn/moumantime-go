package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const TeamWestLandActivityID int64 = 867

// TeamWestLandMarkRules is the activity's server-owned open interval.
type TeamWestLandMarkRules struct{ Begin, End int64 }

// TeamWestLandExploreState must be populated by actual team/exploration
// settlement. The mark route cannot create teams, points, monsters or rewards.
type TeamWestLandExploreState struct {
	Begin    int64
	Teams    map[int64]*TeamWestLandExploreTeam
	NextTeam int64
	Users    map[int64]*TeamWestLandUser
}

type TeamWestLandExploreTeam struct {
	Members                             map[int64]string
	CurrentChapter                      int64
	Points                              map[int64]gameconfig.Row
	Number, Leader, Created, TotalScore int64
	Name                                string
	Applicants                          map[int64]string
	Chapters                            map[int64]*TeamWestLandChapter
	Explorers                           map[int64]*TeamWestLandExplorer
}

// TeamWestLandMarkMonster runs within a transaction covering shared exploration
// and the caller. Preserve the complete original point view for native merging.
func (e *Engine) TeamWestLandMarkMonster(world, actor *storage.Role, rules TeamWestLandMarkRules, args gameconfig.Row) (any, error) {
	if args.N("activityId") != TeamWestLandActivityID || rules.Begin <= 0 || rules.End <= rules.Begin || e.Sec() < rules.Begin || e.Sec() >= rules.End || Get(actor, Key(2004, 8030)) == 0 {
		return nil, Deny("teamWestLand marking unavailable")
	}
	p, err := readPrivate[TeamWestLandExploreState](world, "teamWestLand:explore:867")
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
	if team == nil || len(team.Members) > 2 || args.N("chapterId") <= 0 || args.N("chapterId") != team.CurrentChapter && team.Chapters[args.N("chapterId")] == nil {
		return nil, Deny("teamWestLand team or chapter mismatch")
	}
	points := team.Points
	if chapter := team.Chapters[args.N("chapterId")]; chapter != nil {
		points = chapter.Points
		if chapter.ID == team.CurrentChapter {
			team.Points = points
		}
	}
	point := points[args.N("pointId")]
	if point == nil || point.N("pointId") != args.N("pointId") || point.N("status") < 2 || point.N("belongPlayerId") != actor.ID {
		return nil, Deny("only the point finder may request assistance")
	}
	raw, ok := point["monster"].(map[string]any)
	if !ok {
		return nil, Deny("teamWestLand point has no monster")
	}
	monster := gameconfig.Row(raw)
	if monster.N("finderId") != actor.ID || monster.B("killed") || monster.N("leftHp") <= 0 || monster.N("maxHp") < monster.N("leftHp") || monster.B("marked") || monster.N("helperId") > 0 {
		return nil, Deny("teamWestLand monster cannot be marked")
	}
	monster["marked"] = true
	if err = writePrivate(world, "teamWestLand:explore:867", p); err != nil {
		return nil, err
	}
	return map[string]any{"point": point}, nil
}
