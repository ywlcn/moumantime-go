package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
)

const BudoChampionsKey = "budo:champions:864"

// The tournament producer archives completed sessions and their frozen audience.
// Neither finalRank nor getRoster creates a champion or a worship entitlement.
type BudoChampionsArchive struct {
	Server   int64
	Sessions map[int64]BudoChampionSession
}
type BudoChampionSession struct {
	CompletedAt int64
	Readers     map[int64]string
	Champions   []BudoChampion
}
type BudoChampion struct {
	AreaID   int64  `json:"areaId" msgpack:"areaId"`
	BranchID int64  `json:"branchId" msgpack:"branchId"`
	PlayerID int64  `json:"playerId" msgpack:"playerId"`
	NickName string `json:"nickName" msgpack:"nickName"`
	ServerID int64  `json:"serverId" msgpack:"serverId"`
	Sex      int64  `json:"sex" msgpack:"sex"`
}
type BudoChampionResult struct {
	Session  int64          `json:"session" msgpack:"session"`
	Champion []BudoChampion `json:"champion" msgpack:"champion"`
}

func (e *Engine) BudoChampions(world, actor *storage.Role, activity, session int64) (BudoChampionResult, error) {
	var out BudoChampionResult
	valid := func(n int64) bool { return n > 0 && n <= 9007199254740991 }
	if activity != BudoActivityID || !valid(session) || !valid(actor.ID) || actor.Account == "" || Get(actor, Key(2004, 5070)) == 0 {
		return out, Deny("invalid budo champion query")
	}
	archive, err := readPrivate[BudoChampionsArchive](world, BudoChampionsKey)
	if err != nil {
		return out, err
	}
	p, ok := archive.Sessions[session]
	if !valid(archive.Server) || archive.Server != Get(actor, 1061) || !ok || p.CompletedAt <= 0 || p.CompletedAt > e.Sec() || p.Readers[actor.ID] != actor.Account || len(p.Champions) == 0 {
		return out, Deny("completed budo champion archive unavailable")
	}
	groups := map[string]bool{}
	for _, c := range p.Champions {
		key := fmt.Sprintf("%d/%d", c.AreaID, c.BranchID)
		if !valid(c.AreaID) || !valid(c.BranchID) || !valid(c.PlayerID) || !valid(c.ServerID) || c.NickName == "" || c.Sex < 0 || c.Sex > 2 || groups[key] {
			return out, Deny("invalid budo champion archive")
		}
		groups[key] = true
	}
	return BudoChampionResult{Session: session, Champion: append([]BudoChampion{}, p.Champions...)}, nil
}
