package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func fourSeaRankRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 866
}

func (m *Module) fourSeaRankReward(s *message.Session, q proto.Request, worlds ...string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid fourSea rank request")}, nil
	}
	if !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad()
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return bad()
	}
	field := "rankType"
	if q.Operation == "getRankReward" {
		field = "rankTid"
	}
	typ, ok := message.Integer(obj[field])
	if !ok || typ != 1 && typ != 2 {
		return bad()
	}
	for k, v := range obj {
		if k == "activityId" || k == field {
			continue
		}
		if k != "param" {
			return bad()
		}
		if v != nil && v != "" && v != "0" {
			n, valid := message.Integer(v)
			if !valid || n != 0 {
				return bad()
			}
		}
	}
	world := gameplay.FourSeaLocalWorld
	if len(worlds) > 0 {
		world = worlds[0]
	}
	var out any
	roles, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{
		world: func() *storage.Role {
			return &storage.Role{ID: 9000000001866, Account: world, Attributes: map[string]any{}}
		},
		s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) },
	}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("fourSea role mismatch")
		}
		var er error
		out, er = m.Context.Engine.FourSeaRankReward(rs[world], rs[s.Account], typ, q.Operation != "rankState")
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	changed, err := roles[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	if q.Operation == "getCommonRankReward" {
		out = map[string]any{"awardData": out}
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
}
