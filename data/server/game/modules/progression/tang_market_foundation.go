package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTangMarketFoundation(reg *message.Registry) {
	for _, op := range []string{"upgradeBuild", "upgradePublicize", "upgradeTrain", "upgradeStar", "preSettle", "settle", "appointMate", "guideSettle"} {
		reg.Register("tangMarket", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid tang market fields")}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return refuse()
				}
			}
			var id int64
			var positions, mates []int64
			switch op {
			case "upgradeBuild", "upgradePublicize", "upgradeTrain":
				var ok bool
				id, ok = message.Integer(obj["tid"])
				if !ok || id <= 0 || id > 1000000 || len(obj) != 1 {
					return refuse()
				}
			case "appointMate":
				var a, b bool
				positions, a = songAutoList(obj["tidList"], false)
				mates, b = songAutoList(obj["mateList"], true)
				if !a || !b || len(obj) != 2 {
					return refuse()
				}
			default:
				if len(obj) != 0 {
					return refuse()
				}
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				if op == "appointMate" {
					return m.Context.Engine.TangMarketAppoint(r, positions, mates)
				}
				return m.Context.Engine.TangMarketFoundation(r, op, id)
			})
		})
	}
}
