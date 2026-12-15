package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerBooks(reg *message.Registry) {
	for _, op := range []string{"active", "levelUp", "starUp", "suitLevelUp", "conAdd", "draw"} {
		reg.Register("book", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.Context.Mutate(s, q, func(r *storage.Role) (any, error) {
				obj, err := message.Object(q.Data)
				if err != nil {
					return nil, gameplay.Deny("invalid book request")
				}
				if op == "draw" {
					chapter, a := message.Integer(obj["chapter"])
					count, b := message.Integer(obj["count"])
					item, valid := int64(0), true
					if raw, exists := obj["useItem"]; exists && raw != nil {
						item, valid = message.Integer(raw)
					}
					for key := range obj {
						if key != "chapter" && key != "count" && key != "useItem" {
							valid = false
						}
					}
					if !a || !b || !valid || item < 0 {
						return nil, gameplay.Deny("invalid book draw arguments")
					}
					return m.Context.Engine.BookDraw(r, chapter, count, item)
				}
				if op == "conAdd" {
					if len(obj) != 1 {
						return nil, gameplay.Deny("invalid book progress request")
					}
					ids, err := integers(obj["tidList"])
					if err != nil {
						return nil, err
					}
					return map[string]any{}, m.Context.Engine.BookProgress(r, ids)
				}
				tid, ok := message.Integer(obj["tid"])
				if !ok {
					return nil, gameplay.Deny("invalid book ID")
				}
				count, fields := int64(1), 1
				if op == "levelUp" {
					count, ok = message.Integer(obj["count"])
					fields = 2
				}
				if !ok || len(obj) != fields {
					return nil, gameplay.Deny("invalid book upgrade arguments")
				}
				return map[string]any{}, m.Context.Engine.BookDevelop(r, op, tid, count)
			})
		})
	}
}
