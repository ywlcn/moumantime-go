package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerInventProduction(reg *message.Registry) {
	for _, op := range []string{"invest", "claimProject", "upgradeProject", "research", "decompose"} {
		reg.Register("invent", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.inventMutation(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid invention production request")
				}
				switch op {
				case "invest":
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid invention investment request")
					}
					ids, er := integers(obj["projectUidList"])
					if er != nil {
						return nil, er
					}
					return m.Context.Engine.InventInvest(r, ids)
				case "claimProject", "upgradeProject":
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid invention project request")
					}
					id, valid := message.Integer(obj["projectUid"])
					if !valid {
						return nil, gameplay.Deny("invalid invention project id")
					}
					if op == "claimProject" {
						return m.Context.Engine.InventClaimProject(r, id)
					}
					return m.Context.Engine.InventUpgradeProject(r, id)
				case "research":
					if len(obj) != 3 {
						return nil, gameplay.Deny("invalid invention research request")
					}
					bp, a := message.Integer(obj["blueprintTid"])
					count, b := message.Integer(obj["count"])
					tradeable, c := obj["tradeable"].(bool)
					if !a || !b || !c {
						return nil, gameplay.Deny("invalid invention research arguments")
					}
					return m.Context.Engine.InventResearch(r, bp, count, tradeable)
				case "decompose":
					if len(obj) < 1 || len(obj) > 2 {
						return nil, gameplay.Deny("invalid invention decomposition request")
					}
					ids, er := integers(obj["ids"])
					if er != nil {
						return nil, er
					}
					password := ""
					if raw, exists := obj["password"]; exists && raw != nil {
						var ok bool
						password, ok = raw.(string)
						if !ok {
							return nil, gameplay.Deny("invalid secondary password format")
						}
					}
					return m.Context.Engine.InventDecompose(r, ids, password)
				}
				return nil, gameplay.Deny("unknown invention production request")
			})
		})
	}
}
