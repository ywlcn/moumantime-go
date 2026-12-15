package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerWorld(reg *message.Registry, mobeiScopes ...string) {
	mbWorld, mbUnions := mobeiWorldAccount, unionAccount
	if len(mobeiScopes) > 0 {
		mbWorld = mobeiScopes[0]
	}
	if len(mobeiScopes) > 1 {
		mbUnions = mobeiScopes[1]
	}
	reg.Register("rank", "upvote", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid rank vote")}, nil
		}
		tid, ok := message.Integer(obj["tid"])
		if !ok {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid rank ID")}, nil
		}
		var roles []*storage.Role
		if tid == 201 {
			roles, err = m.unionRankingParticipants(unionAccount, unionInitial)
		} else if tid == 107 || tid == 109 {
			day := (m.Context.Engine.Sec()+28800)/86400 + 1
			current := int64(109)
			if day%2 == 1 {
				current = 107
			}
			if tid != current {
				day--
			}
			var leader *storage.Role
			leader, err = m.Context.Store.MonsterRankLeader(day)
			if leader != nil {
				roles = []*storage.Role{leader}
			}
		} else {
			spec, period, er := m.Context.Engine.NumericRankFactSpec(tid)
			if er != nil {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			roles, err = m.Context.Store.NumericRankLeader(spec, period)
		}
		if err != nil {
			return message.Result{}, err
		}
		shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
		if err != nil {
			return message.Result{}, err
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid rank vote")
			}
			tid, ok := message.Integer(obj["tid"])
			if !ok {
				return nil, gameplay.Deny("invalid rank ID")
			}
			if tid == 201 {
				return m.Context.Engine.UnionRankUpvote(r, shared, roles)
			}
			return m.Context.Engine.RankUpvote(r, roles, tid)
		})
	})
	reg.Register("rank", "getServerRoleRank", func(s *message.Session, q proto.Request) (message.Result, error) {
		if obj, er := message.Object(q.Data); er == nil {
			if tid, ok := message.Integer(obj["tid"]); ok && tid >= 2111 && tid <= 2113 {
				return m.warRankRequest(s, q, "rank", mbUnions)
			}
			if tid, ok := message.Integer(obj["tid"]); ok && tid == 1901 {
				return m.teamPveNextRequest(s, q, "rank", teamPveLobbyAccount)
			}
			if tid, ok := message.Integer(obj["tid"]); ok && (tid == 500 || tid == 501) {
				return m.mobeiRank(s, q, obj, mbWorld, mbUnions, func() *storage.Role { r := unionInitial(); r.Account = mbUnions; return r })
			}
		}
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid rank request")}, nil
		}
		tid, _ := message.Integer(obj["tid"])
		roles, err := m.Context.Store.DisplayRankingProjection(m.Context.Engine.RoleRankingProjection(tid))
		if err != nil {
			return message.Result{}, err
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid rank request")
			}
			tid, a := message.Integer(obj["tid"])
			count, b := message.Integer(obj["count"])
			local, c := obj["local"].(bool)
			if !a || !b || !c || !local {
				return nil, gameplay.Deny("invalid local rank scope")
			}
			if tid >= 1401 && tid <= 1406 {
				return m.Context.Engine.WorldRank(r, tid, count)
			}
			return m.Context.Engine.RoleRank(r, gameplay.PublicRankRoles(roles), tid, count)
		})
	})
	reg.Register("worldConflict", "embattle", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid world formation")
			}
			army, ok := message.Integer(obj["armyTeamTid"])
			if !ok {
				return nil, gameplay.Deny("invalid army type")
			}
			ids, err := integers(obj["giantList"])
			if err != nil {
				return nil, err
			}
			return map[string]any{}, m.Context.Engine.WorldEmbattle(r, army, ids)
		})
	})
	for _, op := range []string{"getSchedule", "getUserPvpData", "getChallengeList", "refresh", "fightReport", "worship", "battle"} {
		op := op
		reg.Register("worldConflict", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				var target int64
				if op == "battle" {
					obj, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid world battle")
					}
					var ok bool
					target, ok = message.Integer(obj["targetId"])
					if !ok {
						return nil, gameplay.Deny("invalid world opponent")
					}
				}
				return m.Context.Engine.World(r, op, target)
			})
		})
	}
}
