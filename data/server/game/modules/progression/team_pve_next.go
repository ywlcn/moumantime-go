package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func teamPveSyncType(op string) int64 {
	if op == "sweep" {
		return 3
	}
	return 0
}
func (m *Module) registerTeamPveNext(reg *message.Registry, world string) {
	for _, op := range []string{"rankRewardList", "gainRankAward"} {
		reg.Register("teamPve", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			return m.teamPveNextRequest(s, q, op, world)
		})
	}
}
func (m *Module) teamPveNextRequest(s *message.Session, q proto.Request, op, world string) (message.Result, error) {
	obj := map[string]any{}
	if q.Data != nil {
		var err error
		obj, err = message.Object(q.Data)
		if err != nil {
			return message.Result{Response: proto.Refuse(q.Sequence, "invalid team pve rank fields")}, nil
		}
	}
	count := int64(100)
	valid := len(obj) == 0
	if op == "rank" {
		tid, a := message.Integer(obj["tid"])
		n, b := message.Integer(obj["count"])
		local, c := obj["local"].(bool)
		valid = len(obj) == 3 && a && b && c && tid == 1901 && !local && n > 0 && n <= 100
		count = n
	}
	if !valid {
		return message.Result{Response: proto.Refuse(q.Sequence, "unexpected team pve rank fields")}, nil
	}
	var data any
	inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, world: func() *storage.Role { return teamPveLobbyInitial(world) }}
	roles, err := m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
		r := rs[s.Account]
		if r.ID != s.RoleID {
			return gameplay.Deny("team pve rank ownership mismatch")
		}
		var err error
		data, err = m.Context.Engine.TeamPveNextCommand(rs[world], r, op, count)
		if err != nil {
			return err
		}
		return m.Context.Engine.Sync(r)
	})
	if err != nil {
		if gameplay.IsRefusal(err) {
			return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
		}
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	dt, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
}
