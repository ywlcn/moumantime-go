package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerSeaTrade(reg *message.Registry) {
	m.registerSeaUnion(reg)
	m.registerSeaRechargePreview(reg)
	m.registerSeaBot(reg)
	reg.Register("seaTrade", "fight", func(s *message.Session, q proto.Request) (message.Result, error) {
		obj, err := message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea fight")}, nil
		}
		args := gameconfig.Row{}
		for k, v := range obj {
			if k == "uuid" {
				u, ok := v.(string)
				if !ok || len(u) == 0 || len(u) > 100 {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid voyage")}, nil
				}
				args[k] = u
				continue
			}
			if k != "targetPlayerId" && k != "unionId" && k != "teamType" && k != "revengeBattleTime" {
				return message.Result{Response: proto.Refuse(q.Sequence, "unknown sea fight field")}, nil
			}
			if k == "unionId" && v == nil {
				continue
			}
			n, ok := message.Integer(v)
			if !ok || n < -9007199254740991 || n > 9007199254740991 || n < 0 && k != "targetPlayerId" {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea fight number")}, nil
			}
			args[k] = n
		}
		if args.N("targetPlayerId") == 0 || args["uuid"] == nil || args.N("teamType") < 5 || args.N("teamType") > 9 {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid personal sea target")}, nil
		}
		if args.N("targetPlayerId") < 0 {
			return m.seaBotBattle(s, q, args)
		}
		return m.seaWorld(s, q, "fight", args)
	})
	for _, op := range []string{"getMatchList", "refreshMatchList", "shipRecord", "shipInfo"} {
		reg.Register("seaTrade", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := gameconfig.Row{}
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea directory request")}, nil
				}
				for k, v := range obj {
					switch {
					case op == "shipRecord" && k == "uuid":
						uuid, ok := v.(string)
						if !ok || len(uuid) == 0 || len(uuid) > 100 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid voyage id")}, nil
						}
						args[k] = uuid
					case op == "shipInfo" && k == "playerId":
						id, ok := message.Integer(v)
						if !ok || id <= 0 || id > 9007199254740991 {
							return message.Result{Response: proto.Refuse(q.Sequence, "invalid player")}, nil
						}
						args[k] = id
					default:
						return message.Result{Response: proto.Refuse(q.Sequence, "unknown sea directory argument")}, nil
					}
				}
			}
			if (op == "shipInfo" && args.N("playerId") == 0) || (op == "shipRecord" && args["uuid"] == nil) {
				return message.Result{Response: proto.Refuse(q.Sequence, "missing sea target")}, nil
			}
			return m.seaWorld(s, q, op, args)
		})
	}
	reg.Register("seaTrade", "pveFight", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 0 {
					return nil, gameplay.Deny("invalid sea tutorial request")
				}
			}
			return m.Context.Engine.SeaGuideFight(r)
		})
	})
	reg.Register("seaTrade", "quickFormation", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			obj, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid sea formation")
			}
			types, err := integers(obj["etypeList"])
			if err != nil || len(types) == 0 || len(types) > 4 {
				return nil, gameplay.Deny("invalid sea formation types")
			}
			slots, ok := obj["teamTidList"].([]any)
			giants, valid := obj["giantTidList"].([]any)
			if !ok || !valid || len(slots) != len(types) || len(giants) != len(types) {
				return nil, gameplay.Deny("invalid sea formation lists")
			}
			seenTypes, seenGiants := map[int64]bool{}, map[int64]bool{}
			for i, kind := range types {
				if seenTypes[kind] {
					return nil, gameplay.Deny("duplicate sea team")
				}
				seenTypes[kind] = true
				ps, er := integers(slots[i])
				if er != nil {
					return nil, er
				}
				gs, er := integers(giants[i])
				if er != nil {
					return nil, er
				}
				if len(ps) != len(gs) || len(ps) > 25 {
					return nil, gameplay.Deny("invalid sea team size")
				}
				values := map[int64]int64{}
				for j, pos := range ps {
					if _, exists := values[pos]; exists {
						return nil, gameplay.Deny("duplicate sea slot")
					}
					if gs[j] <= 0 || seenGiants[gs[j]] {
						return nil, gameplay.Deny("duplicate sea giant")
					}
					seenGiants[gs[j]] = true
					values[pos] = gs[j]
				}
				allSlots, allGiants := []int64{}, []int64{}
				for _, pos := range m.Context.Engine.Config.Tables["GiantTeam"] {
					if pos.N("type") == kind {
						allSlots = append(allSlots, pos.N("tid"))
						allGiants = append(allGiants, values[pos.N("tid")])
						delete(values, pos.N("tid"))
					}
				}
				if len(values) > 0 {
					return nil, gameplay.Deny("foreign sea slot")
				}
				if er = m.Context.Engine.SetSeaTeam(r, kind, allSlots, allGiants); er != nil {
					return nil, er
				}
			}
			return map[string]any{}, nil
		})
	})
	for _, op := range []string{"getLoginInfo", "getShipInfo", "getTradeRecord", "getBattleRecord", "refreshShip", "trade", "getReward"} {
		reg.Register("seaTrade", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			args := gameconfig.Row{}
			if q.Data != nil {
				obj, err := message.Object(q.Data)
				if err != nil {
					return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea request")}, nil
				}
				for k, v := range obj {
					if k != "slotId" && k != "teamType" {
						return message.Result{Response: proto.Refuse(q.Sequence, "unknown sea argument")}, nil
					}
					n, ok := message.Integer(v)
					if !ok || n < 1 || n > 8 {
						return message.Result{Response: proto.Refuse(q.Sequence, "invalid sea argument")}, nil
					}
					args[k] = n
				}
			}
			if op == "getLoginInfo" || op == "getShipInfo" || op == "trade" || op == "getReward" {
				return m.seaWorld(s, q, op, args)
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.SeaPersonal(r, op, args) })
		})
	}
}

func (m *Module) seaWorld(s *message.Session, q proto.Request, op string, args gameconfig.Row) (message.Result, error) {
	current, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(current, 1061)
	scope := fmt.Sprintf("\x00system/sea/%d", server)
	var out any
	initializers := map[string]func() *storage.Role{
		s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
		scope: func() *storage.Role {
			return &storage.Role{ID: 9000000000005, Account: scope, Attributes: map[string]any{}}
		},
	}
	if op == "getLoginInfo" || op == "getMatchList" || op == "refreshMatchList" || op == "shipRecord" || (op == "fight" && args.N("unionId") > 0) {
		initializers[unionAccount] = unionInitial
		initializers[seaUnionAccount] = seaUnionInitial
	}
	targetAccount := ""
	if op == "fight" {
		found, er := m.Context.Store.RolesByID([]int64{args.N("targetPlayerId")})
		if er != nil {
			return message.Result{}, er
		}
		target := found[args.N("targetPlayerId")]
		if target == nil || target.Account == s.Account {
			return message.Result{Response: proto.Refuse(q.Sequence, "sea opponent unavailable")}, nil
		}
		targetAccount = target.Account
		initializers[targetAccount] = func() *storage.Role { return m.Context.Initialize(targetAccount) }
	}
	roles, err := m.Context.Store.TransactionMany(initializers, func(roles map[string]*storage.Role) error {
		r := roles[s.Account]
		if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
			return gameplay.Deny("sea role ownership changed")
		}
		if er := m.Context.Engine.Sync(r); er != nil {
			return er
		}
		before := map[string]any{}
		for k, v := range r.Attributes {
			before[k] = v
		}
		var er error
		if op == "fight" {
			target := roles[targetAccount]
			if target.ID != args.N("targetPlayerId") {
				return gameplay.Deny("sea target ownership changed")
			}
			if args.N("unionId") > 0 {
				out, er = m.Context.Engine.SeaUnionFight(roles[seaUnionAccount], roles[unionAccount], r, target, args)
			} else {
				out, er = m.Context.Engine.SeaFight(roles[scope], r, target, args)
			}
		} else {
			if op == "shipRecord" {
				var found map[string]any
				found, er = m.Context.Engine.SeaUnionDirectory(roles[seaUnionAccount], roles[unionAccount], r, op, args)
				if found != nil {
					out = found
				}
			}
			if er == nil && out == nil {
				out, er = m.Context.Engine.SeaWorld(roles[scope], r, op, args)
			}
			if er == nil && (op == "getMatchList" || op == "refreshMatchList") {
				var unionData map[string]any
				unionData, er = m.Context.Engine.SeaUnionDirectory(roles[seaUnionAccount], roles[unionAccount], r, op, args)
				if er == nil {
					out.(map[string]any)["unionList"] = unionData["unionList"]
				}
			}
		}
		if er != nil {
			return er
		}
		if op == "getLoginInfo" {
			fleet, err := m.Context.Engine.SeaUnionLogin(roles[seaUnionAccount], roles[unionAccount], r)
			if err != nil {
				return err
			}
			if fleet != nil {
				out.(map[string]any)["unionShipInfo"] = fleet
			}
		}
		if er = m.Context.Engine.Sync(r); er != nil {
			return er
		}
		return m.Context.Engine.ObserveActivities(r, before)
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	if targetAccount != "" {
		m.Context.MarkChanged(targetAccount)
	}
	r := roles[s.Account]
	dt, err := r.Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: dt}}
	if activity := m.Context.Engine.ActivityConditions(r); len(activity) > 0 {
		result.Pushes = append(result.Pushes, proto.Push{Sequence: -3, OpCode: 1007, Data: map[string]any{"activityConditionDataList": activity}})
	}
	return result, nil
}
