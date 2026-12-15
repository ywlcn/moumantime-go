package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func budoRankRewardRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == gameplay.BudoActivityID
}
func (m *Module) budoActivityRank(s *message.Session, q proto.Request, op string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("invalid budo rank request")
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(actor, 1061)
	if actor.ID != s.RoleID || server <= 0 {
		return bad("budo rank identity mismatch")
	}
	world := fmt.Sprintf("\x00system/budo/864/%d", server)
	var data any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
		world:     func() *storage.Role { return &storage.Role{ID: 9000000000864, Account: world} },
		s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
	}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID || gameplay.Get(rs[s.Account], 1061) != server {
			return gameplay.Deny("budo rank identity changed")
		}
		var er error
		data, er = m.Context.Engine.BudoActivityRank(rs[world], rs[s.Account], op, obj)
		return er
	})
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	changed, err := rs[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
}
