package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
)

func unionCacheServerID(e *gameplay.Engine, g *gameplay.UnionData, roles []*storage.Role) int64 {
	var memberID, serverID int64
	for _, r := range roles {
		if r == nil || gameplay.Get(r, 1061) <= 0 {
			continue
		}
		if r.ID == g.Leader {
			return gameplay.Get(r, 1061)
		}
		if _, ok := g.Members[r.ID]; ok && (memberID == 0 || r.ID < memberID) {
			memberID, serverID = r.ID, gameplay.Get(r, 1061)
		}
	}
	if serverID > 0 {
		return serverID
	}
	return e.UnionServerID(g)
}
