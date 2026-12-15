package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WarFirstOccupyRank struct {
	RoleID int64 `json:"rid" msgpack:"rid"`
	Score  int64 `json:"score" msgpack:"score"`
}

func warFirstRanks(c *WarCityBattle, unionID int64) []WarFirstOccupyRank {
	out := []WarFirstOccupyRank{}
	for rid, score := range c.Contributions[unionID] {
		if score > 0 {
			out = append(out, WarFirstOccupyRank{RoleID: rid, Score: score})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].RoleID < out[j].RoleID
	})
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}
func (e *Engine) WarCityFirstOccupyInfo(shared, r *storage.Role, city int64) (any, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	row := e.Config.Get("WarCity", city)
	if row == nil || row.N("map") != Get(r, 71041) {
		return nil, Deny("city outside current war map")
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(r.ID)
	if g == nil {
		return nil, Deny("actual union membership required")
	}
	if err = e.WarUnionQualification(g); err != nil {
		return nil, err
	}
	world, err := readWarTerritory(shared)
	if err != nil {
		return nil, err
	}
	owner := int64(0)
	ranks := []WarFirstOccupyRank{}
	if c := world.Cities[city]; c != nil && c.Round == Get(r, 63041) {
		owner = c.FirstOwner
		if c.FirstRanks != nil {
			ranks = append(ranks, c.FirstRanks...)
		}
	}
	return map[string]any{"unionId": owner, "ranks": ranks}, nil
}
