package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

type WonderlandChampionBoat struct {
	BoatLevel  int64 `json:"boatLevel" msgpack:"boatLevel"`
	BoatExp    int64 `json:"boatExp" msgpack:"boatExp"`
	MaxFloorID int64 `json:"maxFloorId" msgpack:"maxFloorId"`
}
type WonderlandChampionMember struct {
	UserID          int64                  `json:"userId" msgpack:"userId"`
	Power           int64                  `json:"power" msgpack:"power"`
	Pos             int64                  `json:"pos" msgpack:"pos"`
	Score           int64                  `json:"score" msgpack:"score"`
	CanPveInviteNum int64                  `json:"canPveInviteNum" msgpack:"canPveInviteNum"`
	UnionData       WonderlandChampionBoat `json:"unionData" msgpack:"unionData"`
}

func (e *Engine) WonderlandRosterQueryAccounts(world, actor *storage.Role, union int64) (map[string]int64, error) {
	_, end, _ := e.activityPeriod()
	if e.Sec() < end {
		return e.WonderlandRosterAccounts(world, actor)
	}
	if union <= 0 {
		return nil, Deny("wonderland champion union required")
	}
	accounts, err := e.WonderlandRankAccounts(world, actor)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, account := range accounts {
		out[account] = 0
	}
	return out, nil
}
func (e *Engine) wonderlandChampionRoster(world, actor *storage.Role, roles map[string]*storage.Role, union int64, ids []int64) (any, error) {
	if union <= 0 {
		return nil, Deny("wonderland champion union required")
	}
	f, err := e.wonderRanks(world, actor, roles)
	if err != nil {
		return nil, err
	}
	if len(f.Union) == 0 || f.Union[0].ID != union {
		return nil, Deny("not wonderland champion union")
	}
	members, ok := f.Members[union]
	if !ok || len(members) == 0 {
		return nil, Deny("wonderland frozen champion roster unavailable")
	}
	selected := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || selected[id] {
			return nil, Deny("invalid wonderland selected player")
		}
		selected[id] = true
	}
	rows := []WonderlandChampionMember{}
	for _, m := range members {
		if len(selected) == 0 || selected[m.UserID] {
			rows = append(rows, m)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].UserID < rows[j].UserID })
	return map[string]any{"userData": rows}, nil
}
