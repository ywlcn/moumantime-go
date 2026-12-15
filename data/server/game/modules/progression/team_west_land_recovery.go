package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) teamWestLandRecoverItem(s *message.Session, q proto.Request) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil || len(obj) != 1 {
		return bad("invalid teamWestLand recovery request")
	}
	id, ok := message.Integer(obj["tid"])
	if !ok || id != 178002 || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("invalid teamWestLand recovery identity")
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(actor, 1061)
	if actor.ID != s.RoleID || server <= 0 {
		return bad("teamWestLand recovery role mismatch")
	}
	world := fmt.Sprintf("\x00system/team-west-land/867/%d", server)
	rows, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role {
		return &storage.Role{ID: 9000000000867, Account: world, Attributes: map[string]any{}}
	}}, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID || gameplay.Get(r, 1061) != server {
			return gameplay.Deny("teamWestLand recovery role changed")
		}
		return m.Context.Engine.TeamWestLandRecoverItem(rs[world], r)
	})
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	snapshot, err := rows[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: map[string]any{}, Changed: snapshot}}, nil
}
