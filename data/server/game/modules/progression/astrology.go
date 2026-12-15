package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerAstrology(reg *message.Registry) {
	for _, op := range []string{"enter", "setUnlockPlay", "draw", "targetedDraw", "levelUpSkill"} {
		reg.Register("astrology", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			refuse := func(reason string) (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
			}
			args := map[string]any{}
			if q.Data != nil {
				var err error
				args, err = message.Object(q.Data)
				if err != nil {
					return refuse("invalid astrology request")
				}
			}
			id, skill, count := int64(0), int64(0), int64(0)
			ids := []int64{}
			valid := true
			switch op {
			case "enter":
				valid = len(args) == 0
			case "setUnlockPlay":
				var err error
				ids, err = integers(args["astrologyIdList"])
				valid = err == nil && len(args) == 1
			case "draw":
				count, valid = message.Integer(args["count"])
				valid = valid && len(args) == 1
			case "targetedDraw":
				var ok bool
				id, valid = message.Integer(args["astrologyId"])
				count, ok = message.Integer(args["count"])
				valid = valid && ok && id > 0 && len(args) == 2
			case "levelUpSkill":
				var ok bool
				id, valid = message.Integer(args["astrologyId"])
				skill, ok = message.Integer(args["skillId"])
				valid = valid && ok && id > 0 && skill > 0 && len(args) == 2
			}
			if !valid {
				return refuse("invalid astrology fields")
			}
			var data any = map[string]any{}
			r, err := m.Context.Store.Transaction(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) }, func(r *storage.Role) error {
				if r.ID != s.RoleID || r.Account != s.Account || gameplay.Get(r, gameplay.Key(2004, 5932)) == 0 {
					return gameplay.Deny("astrology actor unavailable")
				}
				var er error
				switch op {
				case "enter":
					data, er = m.Context.Engine.AstrologyEnter(r)
				case "setUnlockPlay":
					er = m.Context.Engine.AstrologyAcknowledge(r, ids)
				case "draw", "targetedDraw":
					data, er = m.Context.Engine.AstrologyDraw(r, id, count)
				case "levelUpSkill":
					er = m.Context.Engine.AstrologyLevel(r, id, skill)
				}
				if er != nil {
					return er
				}
				return m.Context.Engine.Sync(r)
			})
			if err != nil {
				if gameplay.IsRefusal(err) {
					return refuse(err.Error())
				}
				return message.Result{}, err
			}
			dt, err := r.Snapshot()
			if err != nil {
				return message.Result{}, err
			}
			m.Context.MarkChanged(s.Account)
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
		})
	}
}
