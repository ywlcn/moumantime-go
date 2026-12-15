package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func explorationRankRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && (id == 863 || id == 867)
}

func (m *Module) explorationRank(s *message.Session, q proto.Request, op string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil || !s.Authenticated || s.Account == "" || s.RoleID <= 0 {
		return bad("invalid exploration rank request")
	}
	id, ok := message.Integer(obj["activityId"])
	if !ok || (id != 863 && id != 867) {
		return bad("invalid exploration activity")
	}
	field := "rankTid"
	if op == "list" || op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	tid, ok := message.Integer(obj[field])
	if !ok {
		return bad("invalid exploration rank type")
	}
	typ := int64(161)
	kind := "five-hill"
	if id == 867 {
		typ = 277
		kind = "team-west-land"
	}
	for k, v := range obj {
		switch k {
		case "activityId", field:
		case "bigRankType", "param":
			n, ok := message.Integer(v)
			if v != nil && (!ok || n != 0 && (k != "bigRankType" || n != typ)) {
				return bad("invalid exploration rank partition")
			}
		case "unionId", "onlyLeader":
			if op != "getUnionRankInfo" {
				return bad("unexpected exploration rank field")
			}
		default:
			return bad("unexpected exploration rank field")
		}
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	server := gameplay.Get(actor, 1061)
	if actor.ID != s.RoleID || server <= 0 {
		return bad("exploration rank identity mismatch")
	}
	world := fmt.Sprintf("\x00system/%s/%d/%d", kind, id, server)
	var data any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000000 + id, Account: world, Attributes: map[string]any{}}
	}, unionAccount: unionInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID || gameplay.Get(rs[s.Account], 1061) != server {
			return gameplay.Deny("exploration rank owner changed")
		}
		var er error
		data, er = m.Context.Engine.ExplorationRank(rs[world], rs[unionAccount], rs[s.Account], id, tid, op, obj)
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
