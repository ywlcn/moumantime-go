package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"sort"
)

func (m *Module) activityRankingParticipants(s *message.Session, data any) ([]*storage.Role, error) {
	return m.activityRankingParticipantsMode(s, data, false)
}

func (m *Module) activityRankingParticipantsMode(s *message.Session, data any, display bool) ([]*storage.Role, error) {
	obj, err := message.Object(data)
	var id int64
	if err == nil {
		id, _ = message.Integer(obj["activityId"])
	} else {
		id, _ = message.Integer(data)
	}
	if gameplay.GenericActivityKnown(id) {
		if display && id != 802 {
			return m.Context.Store.DisplayRankingProjection(m.Context.Engine.ActivityRankingProjection(id))
		}
		roles, err := m.Context.Store.RolesByAccount([]string{s.Account})
		if err != nil {
			return nil, err
		}
		actor := roles[s.Account]
		if actor == nil || actor.ID != s.RoleID {
			return nil, gameplay.Deny("activity rank owner mismatch")
		}
		period := m.Context.Engine.RankingActivityPeriod()
		if id == gameplay.RocketActivityID {
			period, _, _, _ = m.Context.Engine.RocketWindow()
		}
		return m.Context.Store.RankingFactParticipants(gameplay.Get(actor, 1061), period, m.Context.Engine.ActivityRankingProjection(id).Data)
	}
	// Non-generic activity consumers use the configured ordinary rank counters.
	tid, _ := message.Integer(obj["rankTid"])
	if tid == 0 {
		tid, _ = message.Integer(obj["rankType"])
	}
	if id == gameplay.PetFightActivityID {
		return m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "3115", "97502004"}, State: []string{"petFight:period"}})
	}
	if display {
		return m.Context.Store.DisplayRankingProjection(m.Context.Engine.RoleRankingProjection(tid))
	}
	return []*storage.Role{}, nil
}

// unionRankingParticipants reads current guild membership, then retrieves only
// those accounts through the authoritative store. It never uses display TTLs.
func (m *Module) unionRankingParticipants(account string, initial func() *storage.Role) ([]*storage.Role, error) {
	shared, err := m.Context.Store.LoadOrCreate(account, initial)
	if err != nil {
		return nil, err
	}
	registry, err := gameplay.ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	seen := map[int64]string{}
	for _, guild := range registry.Guilds {
		for id, member := range guild.Members {
			seen[id] = member.Account
		}
	}
	ids := make([]int64, 0, len(seen))
	for id := range seen {
		if id > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	result := make([]*storage.Role, 0, len(ids))
	for start := 0; start < len(ids); start += 100 {
		batch := ids[start:min(start+100, len(ids))]
		accounts := make([]string, 0, len(batch))
		for _, id := range batch {
			accounts = append(accounts, seen[id])
		}
		rows, err := m.Context.Store.RolesByAccount(accounts)
		if err != nil {
			return nil, err
		}
		for _, id := range batch {
			if r := rows[seen[id]]; r != nil && r.ID == id {
				result = append(result, r)
			}
		}
	}
	return result, nil
}
