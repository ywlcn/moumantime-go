package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerTangMarketExtensions(reg *message.Registry) {
	for _, op := range []string{"getAdAward", "watchAllAd", "itemSettle", "autoUpgradeBuild", "autoUpgradeMateArt", "autoUpgradeStar"} {
		reg.Register("tangMarket", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid tang extension fields")}, nil
			}
			obj := map[string]any{}
			if q.Data != nil {
				var err error
				obj, err = message.Object(q.Data)
				if err != nil {
					return refuse()
				}
			}
			var count int64
			if op == "itemSettle" {
				var ok bool
				count, ok = message.Integer(obj["count"])
				if !ok || count <= 0 || len(obj) != 1 {
					return refuse()
				}
			} else if len(obj) != 0 {
				return refuse()
			}
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) { return m.Context.Engine.TangMarketExtensions(r, op, count) })
		})
	}
}
