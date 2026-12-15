package progression

import (
	"math"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func publicRole(r *storage.Role) map[string]any {
	g := func(id int64) int64 { return gameplay.Get(r, id) }
	return map[string]any{"roleId": r.ID, "name": r.Attributes["7001"], "level": g(5001), "icon": g(4003), "border": g(5003), "bubble": g(8003), "figure": g(3003), "title": g(6003), "titleEndTime": g(gameplay.Key(12003, g(6003))), "badge": g(10003), "giantPower": g(61099), "teamPower": g(49099), "totalPower": g(62099), "historyMaxTotalPower": g(24001), "buildProd": g(12001), "buildProdWorth": g(14001), "offlineTime": g(10001), "online": false, "cacheTime": 0, "vsn": 1, "blessEndTime": g(5067), "blessLv": g(7067), "unionId": g(1052), "serverID": g(1061), "serverName": r.Attributes["2061"], "carTid": g(2098), "instructor": false, "ipLocation": "", "egyptTid": g(1113), "songTitleLv": 0, "propCompare": nil, "praiseCount": g(7065)}
}

// Original profile views derive serverId from roleId / 1e6. Local Initial
// generates hashed IDs independently of server 1, so accept that exact alias
// only for public reads of a persisted local role. Never use it for membership.
func publicServerMatches(r *storage.Role, server int64) bool {
	if r == nil || server <= 0 {
		return false
	}
	stored := gameplay.Get(r, 1061)
	return stored == server || (stored == 1 && r.ID/1000000 == server)
}

func (m *Module) registerRoleCache(reg *message.Registry) {
	reg.Register("server", "getServerRound", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected server round arguments")}, nil
			}
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if actor.ID != s.RoleID || gameplay.Get(actor, 1061) <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid role server")}, nil
		}
		round, err := m.Context.Engine.ServerRound(actor)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: round}}, nil
	})
	reg.Register("leader", "getTopLevelRoleId", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "unexpected top-level query arguments")}, nil
			}
		}
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if actor.ID != s.RoleID || gameplay.Get(actor, 1061) <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid role server")}, nil
		}
		roles, err := m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"1061", "5001"}})
		if err != nil {
			return message.Result{}, err
		}
		top := actor
		for _, candidate := range roles {
			if gameplay.Get(candidate, 1061) != gameplay.Get(actor, 1061) {
				continue
			}
			level, best := gameplay.Get(candidate, 5001), gameplay.Get(top, 5001)
			if level > best || (level == best && candidate.ID < top.ID) {
				top = candidate
			}
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: top.ID}}, nil
	})
	reg.Register("other", "getOtherGiantInfo", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid giant query")}, nil
		}
		id, ok := message.Integer(obj["roleId"])
		server, valid := message.Integer(obj["serverId"])
		if !ok || !valid || id <= 0 || server <= 0 || len(obj) != 2 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid giant owner")}, nil
		}
		roles, err := m.Context.Store.RolesByID([]int64{id})
		if err != nil {
			return message.Result{}, err
		}
		r := roles[id]
		if !publicServerMatches(r, server) {
			return message.Result{Response: proto.Refuse(q.Sequence, "giant owner unavailable")}, nil
		}
		list, err := m.Context.Engine.PublicGiants(r)
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: list}}, nil
	})
	// The local deployment has one server. Return its persisted identity rather
	// than inventing cross-server participants or an empty success response.
	reg.Register("crossInfo", "getCrossSysSidList", func(s *message.Session, q proto.Request) (message.Result, error) {
		mod, ok := message.Integer(q.Data)
		if !ok || mod <= 0 || m.Context.Engine.Config.Get("Mod", mod) == nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid cross-server module")}, nil
		}
		r, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return message.Result{}, err
		}
		if r.ID != s.RoleID || gameplay.Get(r, 1061) <= 0 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid server identity")}, nil
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: []int64{gameplay.Get(r, 1061)}}}, nil
	})
	reg.Register("cache", "getRole", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid role cache query")}, nil
		}
		ids, err := integers(obj["ids"])
		if err != nil || len(ids) > 100 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid role cache IDs")}, nil
		}
		byID, err := m.Context.Store.RolesByID(ids)
		if err != nil {
			return message.Result{}, err
		}
		caches, failed := []any{}, []int64{}
		for _, id := range ids {
			if r := byID[id]; r != nil {
				if err := m.Context.Engine.ProductionDerived(r); err != nil {
					return message.Result{}, err
				}
				profile := publicRole(r)
				var production, worth int64
				for _, build := range m.Context.Engine.Config.Tables["Build"] {
					if build.N("type") == 2 && gameplay.Get(r, gameplay.Key(3020, build.N("tid"))) != 0 {
						rate := gameplay.Get(r, gameplay.Key(7020, build.N("tid")))
						production += rate
						worth += int64(math.Floor(float64(rate) * float64(m.Context.Engine.Config.Get("ProdShow", build.N("res_tid")).N("prod_worth")) / 1000))
					}
				}
				profile["buildProd"], profile["buildProdWorth"] = production, worth
				caches = append(caches, profile)
			} else {
				failed = append(failed, id)
			}
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"caches": caches, "same": []int64{}, "fail": failed}}}, nil
	})
}
