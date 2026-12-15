package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) unionAreaWarEnsureCity(shared *storage.Role, world *UnionAreaWarWorld, players map[string]*storage.Role, guild *UnionData, entry *UnionAreaWarEntry) (*UnionAreaWarCity, error) {
	server := world.ServerID
	key := fmt.Sprintf("union-area-war:city:%d:%d", server, guild.ID)
	city, err := readPrivate[*UnionAreaWarCity](shared, key)
	if err != nil {
		return nil, err
	}
	if city == nil || city.Period != world.Period {
		city = &UnionAreaWarCity{Period: world.Period, ServerID: server, UnionID: guild.ID, Level: 1, LockLevel: 1, Defenders: []UnionAreaWarDefender{}}
		ids := make([]int64, 0, len(entry.Members))
		for id := range entry.Members {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			account := entry.Members[id]
			member, ok := guild.Members[id]
			if !ok || member.Account != account || member.Joined > world.Period+86400 {
				continue
			}
			r := players[account]
			if r == nil || r.ID != id || r.Account != account {
				return nil, ErrUnionParticipants
			}
			if Get(r, 1061) != server || Get(r, Key(2004, 1022)) == 0 {
				continue
			}
			// Authorized local simulator rule; no recovered live HP configuration exists.
			power := int64(0)
			for _, kind := range e.Config.Tables["SoldierType"] {
				power = min(int64(100000000), power+min(int64(100000000), max(int64(0), Get(r, Key(55099, kind.N("tid"))))))
			}
			hp := max(int64(1000), power*10)
			if city.HP > 9007199254740991-hp {
				return nil, Deny("territory city HP overflow")
			}
			city.HP += hp
			city.Defenders = append(city.Defenders, UnionAreaWarDefender{RoleID: id, MaxHP: hp, LeftHP: hp})
		}
		city.BasicHP = city.HP
		city.CurHP = city.HP
		if err = writePrivate(shared, key, city); err != nil {
			return nil, err
		}
	}

	return city, nil
}
