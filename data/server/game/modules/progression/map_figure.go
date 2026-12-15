package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMapFigure(reg *message.Registry) {
	for _, route := range []struct{ module, op, field string }{
		{"build", "mapTypeUnlock", "mapType"},
		{"decorate", "useFigure", "tid"},
	} {
		route := route
		reg.Register(route.module, route.op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil || len(obj) != 1 {
					return nil, gameplay.Deny("invalid map or figure request")
				}
				id, ok := message.Integer(obj[route.field])
				if !ok {
					return nil, gameplay.Deny("invalid map or figure id")
				}
				if route.module == "build" {
					return map[string]any{}, m.Context.Engine.UnlockMapType(r, id)
				}
				return map[string]any{}, m.Context.Engine.UseFigure(r, id)
			})
		})
	}
}
