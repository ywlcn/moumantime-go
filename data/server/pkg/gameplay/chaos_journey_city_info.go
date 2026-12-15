package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

const chaosJourneyCityKey = "chaos-journey:city:v1"

// Local roster rule: freeze actual guilds/members on first query each week,
// ascending guild ID, six guilds per group. Combat is not enabled by this reader.
type ChaosJourneyCityBook struct {
	Period int64
	Guilds map[int64]*ChaosJourneyCityGuild
}
type ChaosJourneyCityGuild struct {
	ID, Group, Level, Exp int64
	Members               map[int64]string
}

func (e *Engine) ChaosJourneyCityInfo(world, actor *storage.Role, activity, energy int64) (any, error) {
	if activity != ChaosJourneyActivityID || energy != 0 || Get(actor, Key(2004, 8022)) == 0 {
		return nil, Deny("chaos city info unavailable")
	}
	team, err := e.FormationBattleTeam(actor, 1)
	if err != nil {
		return nil, err
	}
	power := int64(0)
	for _, g := range team.Giants {
		power += g.Power
	}
	unions, err := ReadUnions(world)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	book, err := readPrivate[*ChaosJourneyCityBook](world, chaosJourneyCityKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != period {
		book = &ChaosJourneyCityBook{Period: period, Guilds: map[int64]*ChaosJourneyCityGuild{}}
		ids := []int64{}
		for id, g := range unions.Guilds {
			if g != nil && len(g.Members) > 0 {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for i, id := range ids {
			g := unions.Guilds[id]
			c := &ChaosJourneyCityGuild{ID: id, Group: int64(i/6 + 1), Level: 1, Members: map[int64]string{}}
			for rid, m := range g.Members {
				c.Members[rid] = m.Account
			}
			book.Guilds[id] = c
		}
		if err = writePrivate(world, chaosJourneyCityKey, book); err != nil {
			return nil, err
		}
	}
	// Both original roster and current membership are required. Joining or moving
	// guilds after the snapshot cannot borrow another guild's qualification.
	unionID, tier, group, level, exp := int64(0), int64(0), int64(0), int64(0), int64(0)
	if g := unions.ForRole(actor.ID); g != nil && g.Members[actor.ID].Account == actor.Account {
		unionID = g.ID
		if c := book.Guilds[g.ID]; c != nil && c.Members[actor.ID] == actor.Account {
			tier = 1
			group = c.Group
			level = c.Level
			exp = c.Exp
		}
	}
	return map[string]any{"myUnionId": unionID, "tier": tier, "groupId": group, "cityLevel": level, "cityBuildExp": exp, "attackPower": fmt.Sprint(power), "cityWarEnabled": false}, nil
}
