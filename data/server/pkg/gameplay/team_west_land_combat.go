package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

func westLandEventType(event int64) int64 {
	if cfg := westLandEventConfig(event); cfg.ID != 0 {
		return cfg.Type
	}
	return event
}
func westLandSpendEnergy(x *TeamWestLandExplorer, n int64) {
	before := x.Spent / 10
	x.Energy -= n
	x.Spent += n
	x.Help += x.Spent/10 - before
}

func westLandMonster(point gameconfig.Row) gameconfig.Row {
	raw, _ := point["monster"].(map[string]any)
	return gameconfig.Row(raw)
}
func westLandAssistTarget(c *TeamWestLandChapter, point gameconfig.Row, id int64) map[string]any {
	m := westLandMonster(point)
	finder := m.N("finderId") == id
	received := m.B("helperRewardReceived")
	if finder {
		received = m.B("finderRewardReceived")
	}
	if !finder && m.N("helperId") != id {
		received = true
	}
	return map[string]any{"chapterId": c.ID, "pointId": point.N("pointId"), "eventId": point.N("eventId"), "finderId": m.N("finderId"), "monster": m, "finderAttacked": m.B("finderAttacked"), "assistantAttacked": m.B("assistantAttacked"), "selfAttacked": finder && m.B("finderAttacked") || m.N("helperId") == id, "selfRewardReceived": received, "reward": westLandRewardPreview(westLandEventConfig(point.N("eventId")).Rewards)}
}
func (e *Engine) teamWestLandCombatCommand(world, actor *storage.Role, rules TeamWestLandTeamRules, p *TeamWestLandExploreState, t *TeamWestLandExploreTeam, x *TeamWestLandExplorer, current *TeamWestLandChapter, op string, args gameconfig.Row) (any, error) {
	var out any
	if op == "assistList" {
		targets := []any{}
		chapters := []int64{}
		for id := range t.Chapters {
			chapters = append(chapters, id)
		}
		sort.Slice(chapters, func(i, j int) bool { return chapters[i] < chapters[j] })
		for _, id := range chapters {
			c := t.Chapters[id]
			ids := []int64{}
			for pointID := range c.Points {
				ids = append(ids, pointID)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			for _, pointID := range ids {
				point := c.Points[pointID]
				m := westLandMonster(point)
				if m != nil && m.B("marked") {
					targets = append(targets, westLandAssistTarget(c, point, actor.ID))
				}
			}
		}
		out = map[string]any{"targets": targets, "helpNum": x.Help}
	} else if op == "teamFundActivateRewardClaim" {
		return nil, Deny("teamWestLand team fund purchase required")
	} else {
		c := t.Chapters[args.N("chapterId")]
		if c == nil {
			return nil, Deny("teamWestLand chapter unavailable")
		}
		point := c.Points[args.N("pointId")]
		if point == nil {
			return nil, Deny("teamWestLand monster unavailable")
		}
		m := westLandMonster(point)
		if m == nil {
			return nil, Deny("teamWestLand monster unavailable")
		}
		finder := m.N("finderId") == actor.ID
		cfg := westLandEventConfig(m.N("eventId"))
		if cfg.ID == 0 {
			return nil, Deny("teamWestLand monster configuration unavailable")
		}
		reward := NewAward()
		damage := int64(0)
		score := int64(0)
		switch op {
		case "attackMonster", "assistAttack":
			if m.B("killed") || m.N("leftHp") <= 0 || x.Energy < 2 {
				return nil, Deny("teamWestLand battle unavailable")
			}
			if op == "attackMonster" {
				if !finder || x.Chapter != c.ID || !e.westLandReachable(c, x.Point, point.N("pointId"), false) || m.B("finderAttacked") {
					return nil, Deny("teamWestLand finder attack unavailable")
				}
				m["finderAttacked"] = true
				x.Point = point.N("pointId")
			} else {
				if finder || !m.B("marked") || m.N("helperId") != 0 || x.Help <= 0 {
					return nil, Deny("teamWestLand assistance unavailable")
				}
				x.Help--
				m["helperId"] = actor.ID
				m["assistantAttacked"] = true
			}
			westLandSpendEnergy(x, 2)
			damage = min(m.N("leftHp"), max(int64(1), m.N("maxHp")*60/100))
			if cfg.Type == 11 {
				damage = m.N("leftHp")
			}
			m["leftHp"] = m.N("leftHp") - damage
			m["killed"] = m.N("leftHp") == 0
			if m.B("killed") {
				point["status"] = int64(4)
				p.Users[actor.ID].Score += cfg.Score
				t.TotalScore += cfg.Score
				score = cfg.Score
				if finder {
					if err := e.grantWestLandPrizes(actor, reward, cfg.Rewards); err != nil {
						return nil, err
					}
					m["finderRewardReceived"] = true
				}
			}
			if err := e.westLandLog(actor, p.Begin, c.ID, point.N("eventId"), 2, reward); err != nil {
				return nil, err
			}
		case "assistReward":
			key := "helperRewardReceived"
			if finder {
				key = "finderRewardReceived"
			} else if m.N("helperId") != actor.ID {
				return nil, Deny("teamWestLand assistance contribution required")
			}
			if !m.B("killed") || m.B(key) {
				return nil, Deny("teamWestLand assistance reward unavailable")
			}
			if err := e.grantWestLandPrizes(actor, reward, cfg.Rewards); err != nil {
				return nil, err
			}
			m[key] = true
			if err := e.westLandLog(actor, p.Begin, c.ID, point.N("eventId"), 2, reward); err != nil {
				return nil, err
			}
		default:
			return nil, Deny("unsupported teamWestLand operation")
		}
		out = map[string]any{"point": point, "self": e.westLandMemberView(p, t, actor.ID), "reward": reward, "helpNum": x.Help, "score": score, "damage": damage, "killed": m.B("killed"), "selfMaxHp": int64(1000), "selfLeftHp": int64(1000), "monsterMaxHp": m.N("maxHp"), "monsterLeftHp": m.N("leftHp")}
	}
	e.westLandProjectEnergy(actor, x)
	actor.Set(Key(13005, 178004), p.Users[actor.ID].Score)
	if err := writePrivate(world, TeamWestLandWorldKey, p); err != nil {
		return nil, err
	}
	return out, nil
}
