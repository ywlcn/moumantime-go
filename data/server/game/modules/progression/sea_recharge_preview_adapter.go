package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

var errSeaPreviewReadOnly = errors.New("sea package preview read only")

func (m *Module) registerSeaRechargePreview(reg *message.Registry) {
	reg.Register("seaTrade", "getGoldFleetRechargeReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		if q.Data != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "unexpected gold fleet preview arguments")}, nil
		}
		var award *gameplay.Award
		_, err := m.Context.Store.Transaction(s.Account, func() *storage.Role { return &storage.Role{Account: s.Account, Attributes: map[string]any{}} }, func(r *storage.Role) error {
			if r.Account != s.Account || r.ID != s.RoleID || r.ID <= 0 {
				return gameplay.Deny("gold fleet preview role unavailable")
			}
			var er error
			award, er = m.Context.Engine.SeaGoldRechargePreview(r)
			if er != nil {
				return er
			}
			return errSeaPreviewReadOnly
		})
		if errors.Is(err, errSeaPreviewReadOnly) {
			return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: award}}, nil
		}
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	})
}
