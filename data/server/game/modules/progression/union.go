package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"sort"
	"strings"
)

const unionAccount = "\x00system/unions"

func unionInitial() *storage.Role {
	return &storage.Role{ID: 9000000000003, Account: unionAccount, Attributes: map[string]any{}}
}

func (m *Module) registerUnions(reg *message.Registry) {
	reg.Register("rank", "getServerUnionRank", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid union rank request")}, nil
		}
		tid, a := message.Integer(obj["tid"])
		if a && tid >= 2101 && tid <= 2103 {
			return m.warRankRequest(s, q, "rank", unionAccount)
		}
		count, b := message.Integer(obj["count"])
		local, c := obj["local"].(bool)
		if !a || !b || !c || !local || (tid != 201 && tid != 202) {
			return message.Result{Response: proto.Refuse(q.Sequence, "union rank scope unavailable")}, nil
		}
		shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
		if err != nil {
			return message.Result{}, err
		}
		var roles []*storage.Role
		if tid == 201 {
			roles, err = m.Context.Store.DisplayRankingProjection(storage.RankingProjection{Attributes: []string{"62099"}})
			if err != nil {
				return message.Result{}, err
			}
		}
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			return m.Context.Engine.UnionRankByTid(r, shared, roles, tid, count)
		})
	})
	reg.Register("cache", "getUnion", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid union cache query")}, nil
		}
		ids, err := integers(obj["ids"])
		if err != nil || len(ids) > 100 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid union IDs")}, nil
		}
		shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
		if err != nil {
			return message.Result{}, err
		}
		u, err := gameplay.ReadUnions(shared)
		if err != nil {
			return message.Result{}, err
		}
		caches, failed := []any{}, []int64{}
		memberSet := map[int64]bool{}
		for _, id := range ids {
			if g := u.Guilds[id]; g != nil {
				if g.Leader > 0 {
					memberSet[g.Leader] = true
				}
				for memberID := range g.Members {
					memberSet[memberID] = true
				}
			}
		}
		memberIDs := make([]int64, 0, len(memberSet))
		for id := range memberSet {
			memberIDs = append(memberIDs, id)
		}
		sort.Slice(memberIDs, func(i, j int) bool { return memberIDs[i] < memberIDs[j] })
		members := []*storage.Role{}
		for start := 0; start < len(memberIDs); start += 100 {
			found, er := m.Context.Store.RolesByID(memberIDs[start:min(start+100, len(memberIDs))])
			if er != nil {
				return message.Result{}, er
			}
			for _, member := range found {
				members = append(members, member)
			}
		}
		for _, id := range ids {
			if g := u.Guilds[id]; g != nil {
				caches = append(caches, map[string]any{"uid": g.ID, "name": g.Name, "level": g.Level, "leader": g.Leader, "flag": g.Flag, "decoration": 0, "leadership": gameplay.UnionPower(g, members), "cacheTime": 0, "vsn": 1, "trophiesCount": []any{}, "medalType": []any{}, "serverId": unionCacheServerID(m.Context.Engine, g, members)})
			} else if npc := gameplay.ActivityDisplayUnionCache(id, m.Context.Engine.ServerID()); npc != nil {
				caches = append(caches, npc)
			} else {
				failed = append(failed, id)
			}
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{"caches": caches, "same": []int64{}, "fail": failed}}}, nil
	})
	for _, op := range []string{"river:upgrade", "boss:fight", "boss:gainBoxAward", "boss:gainDmgAward", "boss:getBoxAwardInfo", "boss:getBoxAwardList", "boss:oneKeyGainBox", "create", "transfer", "cancelTransfer", "confirmTransfer", "askJoin", "randomJoin", "modify", "agreeJoin", "leave", "kick", "setJob", "transLeader", "config", "refuseAllJoin", "build", "buildAward", "buildGreatWall", "bargain", "bargainBuy", "unionAid", "aidOthers", "getAidList", "confirmEnter", "confirmPopupJob", "confirmPopupLevel"} {
		module := "union"
		operation := op
		if op == "river:upgrade" {
			module, operation = "river", "upgrade"
		}
		if strings.HasPrefix(op, "boss:") {
			module, operation = "unionBoss", strings.TrimPrefix(op, "boss:")
		}
		if op == "unionAid" || op == "aidOthers" || op == "getAidList" {
			module = "tech"
		}
		reg.Register(module, operation, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := map[string]any{}
			if q.Data != nil {
				var err error
				args, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid union request")}, nil
				}
			}
			if op == "river:upgrade" && len(args) != 0 {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid river upgrade request")}, nil
			}
			for key, value := range args {
				switch key {
				case "unionId", "roleId", "toRoleId", "job", "flag", "type", "requireAge", "carriage", "decoration", "stageTid", "index":
					number, ok := message.Integer(value)
					if !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid union integer")}, nil
					}
					args[key] = number
				case "isAd", "randAdd", "randJoin", "needAge", "useItem", "batch":
					if _, ok := value.(bool); !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid union flag")}, nil
					}
				case "name", "notice", "declare":
					if _, ok := value.(string); !ok {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid union text")}, nil
					}
				}
			}
			for attempt := 0; attempt < 3; attempt++ {
				shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
				if err != nil {
					return message.Result{}, err
				}
				if op == "randomJoin" {
					u, err := gameplay.ReadUnions(shared)
					if err != nil {
						return message.Result{}, err
					}
					actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
					if err != nil {
						return message.Result{}, err
					}
					candidates := []int64{}
					for id, g := range u.Guilds {
						if g.RandomJoin && len(g.Members) < int(m.Context.Engine.Config.Get("Union", g.Level).N("people_limit")) && (!g.NeedAge || gameplay.Get(actor, 1007) >= g.RequireAge) {
							candidates = append(candidates, id)
						}
					}
					if len(candidates) == 0 {
						return message.Result{Response: proto.Refuse(q.Sequence, "no open union available")}, nil
					}
					sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })
					args["unionId"] = candidates[0]
				}
				target := gameconfig.Number(args["roleId"])
				if v := gameconfig.Number(args["toRoleId"]); v != 0 {
					target = v
				}
				accounts, err := gameplay.UnionParticipants(shared, s.RoleID, gameconfig.Number(args["unionId"]), target)
				if err != nil {
					return message.Result{}, err
				}
				initializers := map[string]func() *storage.Role{unionAccount: unionInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
				for _, account := range accounts {
					account := account
					initializers[account] = func() *storage.Role { return m.Context.Initialize(account) }
				}
				var data any
				var activityData []any
				roles, err := m.Context.Store.TransactionMany(initializers, func(roles map[string]*storage.Role) error {
					actor := roles[s.Account]
					if actor.ID != s.RoleID {
						return gameplay.Deny("role ownership mismatch")
					}
					observed := map[string]map[string]any{}
					for account, r := range roles {
						if account != unionAccount {
							if err := m.Context.Engine.Sync(r); err != nil {
								return err
							}
							observed[account] = map[string]any{}
							for key, value := range r.Attributes {
								observed[account][key] = value
							}
						}
					}
					var err error
					data, err = m.Context.Engine.UnionCommand(roles[unionAccount], roles, actor, op, args)
					if err != nil {
						return err
					}
					for account, r := range roles {
						if account != unionAccount {
							if err := m.Context.Engine.Sync(r); err != nil {
								return err
							}
							if err := m.Context.Engine.ObserveActivities(r, observed[account]); err != nil {
								return err
							}
						}
					}
					activityData = m.Context.Engine.ActivityConditions(actor)
					return nil
				})
				if errors.Is(err, gameplay.ErrUnionParticipants) {
					continue
				}
				if err != nil {
					if gameplay.IsRefusal(err) {
						return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
					}
					return message.Result{}, err
				}
				for account := range roles {
					if account != unionAccount && account != s.Account {
						m.Context.MarkChanged(account)
					}
				}
				dt, err := roles[s.Account].Snapshot()
				if err != nil {
					return message.Result{}, err
				}
				result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}
				if len(activityData) > 0 {
					result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": activityData}})
				}
				return result, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "union changed; retry request")}, nil
		})
	}
	for _, op := range []string{"queryList", "getUnionDetail", "findUnion", "queryMembers", "joinList", "randShowMember", "getGreatWallBuildRank", "getGreatWallBuildRoles", "bargainRecord", "noBargain"} {
		reg.Register("union", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := map[string]any{}
			if q.Data != nil {
				var err error
				args, err = message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid union query")}, nil
				}
			}
			if value, exists := args["unionId"]; exists {
				number, ok := message.Integer(value)
				if !ok {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid union ID")}, nil
				}
				args["unionId"] = number
			}
			shared, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
			if err != nil {
				return message.Result{}, err
			}
			actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
			if err != nil {
				return message.Result{}, err
			}
			data, err := m.Context.Engine.UnionQuery(shared, actor, op, args)
			if err != nil {
				if gameplay.IsRefusal(err) {
					return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
				}
				return message.Result{}, err
			}
			all, err := m.unionRankingParticipants(unionAccount, unionInitial)
			if err != nil {
				return message.Result{}, err
			}
			known := map[int64]*storage.Role{}
			for _, r := range all {
				known[r.ID] = r
			}
			memberInfo := func(id, job, joined int64) map[string]any {
				info := map[string]any{"id": id, "roleId": id, "job": job, "joinTime": joined, "total_power": int64(0), "day_contrib": int64(0), "total_contrib": int64(0), "grade": int64(0)}
				if r := known[id]; r != nil {
					info["total_power"] = gameplay.Get(r, 62099)
					info["day_contrib"] = gameplay.Get(r, 2051)
					info["total_contrib"] = gameplay.Get(r, 3051)
				}
				return info
			}
			u, err := gameplay.ReadUnions(shared)
			if err != nil {
				return message.Result{}, err
			}
			decorate := func(info map[string]any) {
				g := u.Guilds[gameconfig.Number(info["id"])]
				if g == nil {
					return
				}
				members := []any{}
				var total int64
				for _, member := range g.Members {
					r := known[member.ID]
					if r == nil {
						continue
					}
					power := gameplay.Get(r, 62099)
					total += power
					members = append(members, memberInfo(member.ID, member.Job, member.Joined))
				}
				info["members"], info["totalPower"], info["power"], info["trophies"] = members, total, total, []any{}
				if leader := known[g.Leader]; leader != nil {
					info["leaderName"] = leader.Attributes["7001"]
				}
			}
			if info, ok := data.(map[string]any); ok {
				decorate(info)
			}
			if op == "queryList" {
				for _, info := range data.([]any) {
					decorate(info.(map[string]any))
				}
			}
			if op == "queryMembers" {
				out := []any{}
				for _, entry := range data.([]any) {
					info := entry.(map[string]any)
					out = append(out, memberInfo(gameconfig.Number(info["id"]), gameconfig.Number(info["job"]), gameconfig.Number(info["joinTime"])))
				}
				data = out
			}
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data}}, nil
		})
	}
}
