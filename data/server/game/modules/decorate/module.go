package decorate

import (
	"shiguang/game/message"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

type Module struct{ Context *message.Context }

func (*Module) Name() string { return "decorate" }
func (m *Module) RegisterHandlers(r *message.Registry) {
	r.Register("decorate", "initSex", func(s *message.Session, q proto.Request) (message.Result, error) {
		d, e := message.Object(q.Data)
		if e != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid decoration")}, nil
		}
		sex, ok := message.Integer(d["tid"])
		if !ok || (sex != 1 && sex != 2) {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid sex")}, nil
		}
		changed := []any{}
		_, err := m.Context.Store.Transaction(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) }, func(p *storage.Role) error {
			old, _ := message.Integer(p.Attributes["9003"])
			if old != 0 {
				return nil
			}
			p.Set(9003, sex)
			p.Set(3003, sex)
			p.Set(4003, sex)
			changed = []any{9003, sex, 3003, sex, 4003, sex}
			return nil
		})
		if err != nil {
			return message.Result{}, err
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}, Changed: changed}}, nil
	})
}
