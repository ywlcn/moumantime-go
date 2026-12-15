package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
	"strconv"
)

func (m *Module) registerBuildSettings(reg *message.Registry) {
	for _, op := range []string{"switchMap", "appointEmbassy", "quickUpgradeCheck", "childAutoCheck", "buildUnlockTool", "autoAppoint", "childAllLevelUp"} {
		op := op
		reg.Register("build", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid building settings")
				}
				switch op {
				case "childAllLevelUp":
					build, ok := message.Integer(obj["buildTid"])
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid factory batch request")
					}
					f := m.Context.Engine.Factory(build)
					if f == nil || gameplay.Get(r, gameplay.Key(3020, build)) == 0 {
						return nil, gameplay.Deny("factory building locked")
					}
					row := m.Context.Engine.BuildLevel(build, gameplay.Get(r, gameplay.Key(2020, build)))
					if row == nil {
						return nil, gameplay.Deny("factory level configuration missing")
					}
					count := row.N("factory_lv_limit") - gameplay.Get(r, gameplay.Key(27020, f.N("tid")))
					if count < 0 {
						return nil, gameplay.Deny("invalid factory level state")
					}
					if count > 0 {
						if err := m.Context.Engine.FactoryLevel(r, f.N("tid"), count); err != nil {
							return nil, err
						}
					}
				case "autoAppoint":
					remove, ok := obj["remove"].(bool)
					if !ok {
						return nil, gameplay.Deny("invalid auto appointment mode")
					}
					if remove {
						if len(obj) != 1 {
							return nil, gameplay.Deny("unexpected remove arguments")
						}
						return map[string]any{}, m.Context.Engine.AutoAppoint(r, true, nil, nil)
					}
					if len(obj) != 4 {
						return nil, gameplay.Deny("incomplete appointment layout")
					}
					groups := map[string]map[int64]int64{}
					for _, field := range []string{"giants", "embassies", "relatives"} {
						values, err := message.Object(obj[field])
						if err != nil || len(values) > 500 {
							return nil, gameplay.Deny("invalid appointment group")
						}
						group := map[int64]int64{}
						for raw, v := range values {
							id, err := strconv.ParseInt(raw, 10, 64)
							build, valid := message.Integer(v)
							if err != nil || !valid || id <= 0 || strconv.FormatInt(id, 10) != raw {
								return nil, gameplay.Deny("invalid appointment mapping")
							}
							group[id] = build
						}
						groups[field] = group
					}
					return map[string]any{}, m.Context.Engine.AutoAppointRelatives(r, false, groups["giants"], groups["embassies"], groups["relatives"])
				case "buildUnlockTool":
					id, ok := message.Integer(obj["tid"])
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid tool request")
					}
					if err := m.Context.Engine.UnlockBuildTool(r, id); err != nil {
						return nil, err
					}
				case "switchMap":
					id, ok := message.Integer(obj["mapType"])
					row := m.Context.Engine.Config.Get("MapType", id)
					if !ok || len(obj) != 1 || row == nil || row.N("map_type") != 0 || gameplay.Get(r, gameplay.Key(14020, id)) == 0 {
						return nil, gameplay.Deny("map unavailable")
					}
					if err := m.Context.Engine.SettleProduction(r); err != nil {
						return nil, err
					}
					r.Set(25001, id)
				case "appointEmbassy":
					id, ok := message.Integer(obj["giantTid"])
					if !ok || len(obj) < 1 || len(obj) > 2 {
						return nil, gameplay.Deny("invalid envoy")
					}
					var build int64
					if value, exists := obj["buildTid"]; exists {
						var ok bool
						build, ok = message.Integer(value)
						if !ok {
							return nil, gameplay.Deny("invalid envoy building")
						}
					} else if len(obj) != 1 {
						return nil, gameplay.Deny("unknown envoy argument")
					}
					if err := m.Context.Engine.AppointEmbassy(r, id, build); err != nil {
						return nil, err
					}
				default:
					check, ok := obj["check"].(bool)
					if !ok || len(obj) != 1 {
						return nil, gameplay.Deny("invalid building toggle")
					}
					mod, field := int64(128), int64(22020)
					if op == "childAutoCheck" {
						mod, field = 6300, 13020
					}
					if gameplay.Get(r, gameplay.Key(2004, mod)) == 0 {
						return nil, gameplay.Deny("building toggle locked")
					}
					value := int64(0)
					if check {
						value = 1
					}
					r.Set(field, value)
				}
				return map[string]any{}, nil
			})
		})
	}
}
