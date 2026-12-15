package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMainline(reg *message.Registry) {
	m.registerMarketActions(reg)
	m.registerHorse(reg)
	m.registerBowl(reg)
	m.registerConsumables(reg)
	m.registerWorld(reg)
	m.registerActivities(reg)
	m.registerTower(reg)
	m.registerPVP(reg)
	m.registerMate(reg)
	m.registerAssist(reg)
	for _, op := range []string{"getMatchList", "refreshMatchList", "fight", "getRankTop3", "getRankTop100", "gainAchievement", "getReport", "rewardList"} {
		op := op
		reg.Register("climb", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if op == "getReport" {
					return e.ClimbReports(r)
				}
				if op == "gainAchievement" || op == "rewardList" {
					obj, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid climb request")
					}
					key := "tid"
					if op == "rewardList" {
						key = "type"
					}
					id, ok := message.Integer(obj[key])
					if !ok {
						return nil, gameplay.Deny("invalid climb argument")
					}
					if op == "rewardList" {
						return e.ClimbRewardList(r, id)
					}
					return e.ClimbAchievement(r, id)
				}
				if op == "fight" {
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid climb request")
					}
					rank, a := message.Integer(v["rank"])
					count, b := message.Integer(v["count"])
					target, c := message.Integer(v["targetId"])
					if !a || !b || !c {
						return nil, gameplay.Deny("invalid climb arguments")
					}
					return e.ClimbFight(r, rank, count, target)
				}
				if op == "refreshMatchList" {
					if err := gameplay.Spend(r, e.Config.Constants.N("CLIMB_MATCH_COST"), e.Config.Constants.N("CLIMB_MATCH_COST_COUNT")); err != nil {
						return nil, err
					}
				}
				if op == "getRankTop3" || op == "getRankTop100" {
					return []any{}, nil
				}
				return e.ClimbMatches(r)
			})
		})
	}
	for _, op := range []string{"build", "levelUp", "addGoods", "settleAward", "wareLevelUp"} {
		op := op
		reg.Register("market", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if op == "settleAward" {
					return e.MarketAward(r)
				}
				if op == "wareLevelUp" {
					return map[string]any{}, e.MarketWarehouse(r)
				}
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid market request")
				}
				id, ok := message.Integer(v["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid market ID")
				}
				if op == "addGoods" {
					slots, err := integers(v["slots"])
					if err != nil {
						return nil, err
					}
					counts, err := integers(v["counts"])
					if err != nil {
						return nil, err
					}
					return map[string]any{}, e.MarketStock(r, id, slots, counts)
				}
				return map[string]any{}, e.MarketBuild(r, id, op == "levelUp")
			})
		})
	}
	reg.Register("tour", "tour", func(s *message.Session, q proto.Request) (message.Result, error) {
		return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
			v, err := message.Object(q.Data)
			if err != nil {
				return nil, gameplay.Deny("invalid tour")
			}
			id, ok := message.Integer(v["mapType"])
			batch, valid := v["isBatch"].(bool)
			if !ok || !valid {
				return nil, gameplay.Deny("invalid tour arguments")
			}
			return m.Context.Engine.Tour(r, id, batch)
		})
	})
	for _, op := range []string{"unlockCar", "setUseCar", "carStarLevelUp", "carImprove", "carBaseAddExp", "carBaseStarUp"} {
		op := op
		reg.Register("car", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				id := int64(0)
				if op != "carStarLevelUp" && op != "carBaseAddExp" && op != "carBaseStarUp" {
					v, err := message.Object(q.Data)
					if err != nil {
						return nil, gameplay.Deny("invalid car request")
					}
					var ok bool
					id, ok = message.Integer(v["tid"])
					if !ok {
						return nil, gameplay.Deny("invalid car ID")
					}
				}
				return map[string]any{}, m.Context.Engine.Car(r, op, id)
			})
		})
	}
	for _, op := range []string{"refresh", "reset", "fightWin", "fightFail"} {
		op := op
		reg.Register("hunt", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.Hunt(r, op) })
		})
	}
	for _, route := range [][2]string{{"build", "appoint"}, {"tech", "speedUpAd"}, {"box", "openBox"}, {"box", "openAllBox"}, {"box", "gainBoxAward"}} {
		route := route
		reg.Register(route[0], route[1], func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				e := m.Context.Engine
				if route[1] == "openAllBox" {
					a, err := e.OpenAllBoxes(r)
					return map[string]any{"award": a}, err
				}
				v, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid request")
				}
				switch route[1] {
				case "appoint":
					id, ok := message.Integer(v["giantTid"])
					if !ok {
						return nil, gameplay.Deny("invalid giant")
					}
					build := int64(0)
					if raw, exists := v["buildTid"]; exists {
						build, ok = message.Integer(raw)
						if !ok {
							return nil, gameplay.Deny("invalid building")
						}
					}
					return map[string]any{}, e.Appoint(r, id, build)
				case "speedUpAd":
					paid, ok := v["useDiamond"].(bool)
					if !ok {
						return nil, gameplay.Deny("invalid acceleration")
					}
					return map[string]any{}, e.ResearchSpeedUp(r, paid)
				case "openBox":
					id, ok := message.Integer(v["boxId"])
					n, valid := message.Integer(v["count"])
					if !ok || !valid {
						return nil, gameplay.Deny("invalid box")
					}
					a, err := e.OpenBox(r, id, n)
					return map[string]any{"award": a}, err
				case "gainBoxAward":
					batch, ok := v["isBatch"].(bool)
					if !ok {
						return nil, gameplay.Deny("invalid batch")
					}
					return e.BoxScoreAward(r, batch)
				}
				return nil, gameplay.Deny("unknown mainline operation")
			})
		})
	}
}
