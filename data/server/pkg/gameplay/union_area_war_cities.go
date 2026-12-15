package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

type UnionAreaWarDefender struct {
	RoleID int64 `json:"roleId" msgpack:"roleId"`
	MaxHP  int64 `json:"maxHp" msgpack:"maxHp"`
	LeftHP int64 `json:"leftHp" msgpack:"leftHp"`
}

// This local initial state is persisted once per signup period. Querying does
// not heal defenders, replenish the city, or change construction progress.
type UnionAreaWarCity struct {
	Period, ServerID, UnionID                 int64
	Level, LockLevel, Exp, BasicHP, HP, CurHP int64
	DonateUnionRank, LockDonateRank, GoodNum  int64
	Up                                        bool
	Defenders                                 []UnionAreaWarDefender
}

func (e *Engine) UnionAreaWarCities(shared, actor *storage.Role, players map[string]*storage.Role, op string, args gameconfig.Row) (any, error) {
	if op != "stronghold_detail" && op != "defenders" {
		return nil, Deny("territory city operation unavailable")
	}
	if args.N("activityId") != UnionAreaWarActivityID || Get(actor, 1061) <= 0 || Get(actor, Key(2004, 1022)) == 0 {
		return nil, Deny("territory city unavailable")
	}
	server := Get(actor, 1061)
	world, err := e.unionAreaWarWorld(shared, players, server)
	if err != nil {
		return nil, err
	}
	if world.Frozen == 0 {
		return nil, Deny("territory city signup not frozen")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	if guild == nil || guild.ID != args.N("unionId") || guild.Members[actor.ID].Account != actor.Account || guild.Members[actor.ID].Joined > world.Period+86400 {
		return nil, Deny("territory own city qualification required")
	}
	var entry *UnionAreaWarEntry
	for i := range world.Entries {
		if int64(i) >= unionAreaWarCutoff {
			break
		}
		r := &world.Entries[i]
		if r.Union == guild.ID && r.ServerID == server && r.Members[actor.ID] == actor.Account {
			entry = r
			break
		}
	}
	if entry == nil {
		return nil, Deny("territory own city qualification required")
	}
	if _, err = e.unionAreaWarAdvanceRound(shared, world, players); err != nil {
		return nil, err
	}
	city, err := e.unionAreaWarEnsureCity(shared, world, players, guild, entry)
	if err != nil {
		return nil, err
	}
	if city.ServerID != server || city.UnionID != guild.ID {
		return nil, Deny("territory city ownership mismatch")
	}
	found := false
	for _, d := range city.Defenders {
		if d.RoleID == actor.ID {
			found = true
			break
		}
	}
	if !found {
		return nil, Deny("territory defender not in city roster")
	}
	if op == "defenders" {
		return map[string]any{"defenderInfo": city.Defenders}, nil
	}
	city.DonateUnionRank = 0
	if city.GoodNum > 0 {
		city.DonateUnionRank = 1
		for _, other := range world.Entries {
			if other.Union == city.UnionID || other.ServerID != city.ServerID {
				continue
			}
			prior, er := readPrivate[*UnionAreaWarCity](shared, fmt.Sprintf("union-area-war:city:%d:%d", other.ServerID, other.Union))
			if er != nil {
				return nil, er
			}
			if prior != nil && prior.Period == world.Period && (prior.GoodNum > city.GoodNum || prior.GoodNum == city.GoodNum && prior.UnionID < city.UnionID) {
				city.DonateUnionRank++
			}
		}
	}
	donateInfo, err := e.unionAreaWarDonateInfo(actor, world.Period, guild.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"areaInfo": map[string]any{"lv": city.Level, "lockLv": city.LockLevel, "exp": city.Exp, "hp": city.HP, "curHp": city.CurHP, "lockDonateRank": city.LockDonateRank},
		"basicHp":  city.BasicHP, "donateUnionRank": city.DonateUnionRank, "goodNum": city.GoodNum, "donateInfo": donateInfo, "up": city.Up,
	}, nil
}
