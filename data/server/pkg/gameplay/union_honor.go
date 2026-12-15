package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
)

// UnionHonorScore follows MUnion.checkTrophyTask and condition 294. It consumes
// committed personal fields; it does not manufacture trophies or monthly honor.
func (e *Engine) UnionHonorScore(actor *storage.Role) (int64, error) {
	const limit int64 = 9007199254740991
	score := Get(actor, 41051)
	if score < 0 || score > limit {
		return 0, Deny("invalid union honor")
	}
	for key, value := range actor.Attributes {
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil || id%100000 != 40051 || id < 100000 {
			continue
		}
		count := gameconfig.Number(value)
		if count == 0 {
			continue
		}
		trophy := e.Config.Get("Trophy", id/100000)
		if trophy == nil || count < 0 {
			return 0, Deny("invalid committed union trophy")
		}
		typ := e.Config.Get("TrophyType", trophy.N("type"))
		weight := typ.N("score")
		if weight <= 0 || count > (limit-score)/weight {
			return 0, Deny("union honor score overflow or invalid trophy type")
		}
		score += count * weight
	}
	return score, nil
}

// Caller must hold actor and union registry in the same storage transaction.
func (e *Engine) UnionHonorClaim(shared, actor *storage.Role, kind, tid int64) (*Award, error) {
	if kind != 1 || Get(actor, Key(2004, 6111)) == 0 {
		return nil, Deny("union honor reward unavailable")
	}
	unions, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	if guild == nil || guild.Members[actor.ID].Account != actor.Account {
		return nil, Deny("not a current union member")
	}
	row := e.Config.Get("TrophyRoad", tid)
	if row == nil || row.N("type") != 1 {
		return nil, Deny("invalid trophy road reward")
	}
	if Get(actor, Key(44051, tid)) != 0 {
		return nil, Deny("trophy road reward already claimed")
	}
	score, err := e.UnionHonorScore(actor)
	if err != nil {
		return nil, err
	}
	if score < row.N("score") {
		return nil, Deny("insufficient trophy road score")
	}
	ids, counts := row.A("items"), row.A("counts")
	if len(ids) == 0 || len(ids) != len(counts) {
		return nil, Deny("invalid trophy road reward configuration")
	}
	award := NewAward()
	for i, id := range ids {
		count := gameconfig.Number(counts[i])
		if count <= 0 {
			return nil, Deny("invalid trophy road reward count")
		}
		if err := e.Grant(actor, award, gameconfig.Number(id), count); err != nil {
			return nil, err
		}
	}
	actor.Set(Key(44051, tid), 1)
	return award, nil
}
