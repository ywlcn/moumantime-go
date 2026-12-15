package progression

import (
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func evergrandeRankRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 865
}
func (m *Module) evergrandeRank(s *message.Session, q proto.Request, op string) (message.Result, error) {
	bad := func(reason string) (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
	}
	obj, err := message.Object(q.Data)
	if err != nil {
		return bad("invalid evergrande rank")
	}
	field := "rankTid"
	if op == "list" || op == "rankState" || op == "getCommonRankReward" {
		field = "rankType"
	}
	tid, ok := message.Integer(obj[field])
	if !ok || tid != 1101 && tid != 1102 {
		return bad("invalid evergrande rank type")
	}
	for key, raw := range obj {
		switch key {
		case "activityId", field:
		case "bigRankType":
			n, ok := message.Integer(raw)
			if raw != nil && (!ok || n != 0 && n != 223) {
				return bad("invalid evergrande rank partition")
			}
		case "param":
			n, ok := message.Integer(raw)
			if raw != nil && (!ok || n != 0) {
				return bad("invalid evergrande rank param")
			}
		case "unionId", "onlyLeader":
			if op != "getUnionRankInfo" {
				return bad("unexpected evergrande union fields")
			}
		default:
			return bad("unexpected evergrande rank field")
		}
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	if actor.ID != s.RoleID {
		return bad("invalid evergrande rank owner")
	}
	world := fmt.Sprintf("\x00system/evergrande/%d", gameplay.Get(actor, 1061))
	unions, err := m.Context.Store.LoadOrCreate(unionAccount, unionInitial)
	if err != nil {
		return message.Result{}, err
	}
	accounts, err := gameplay.LocalEvergrandeAccounts(unions)
	if err != nil {
		return message.Result{}, err
	}
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000865, Account: world, Attributes: map[string]any{}}
	}, unionAccount: unionInitial, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
	for _, account := range accounts {
		makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
	}
	var data any
	rs, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		current, er := gameplay.LocalEvergrandeAccounts(rs[unionAccount])
		if er != nil {
			return er
		}
		for _, account := range current {
			if rs[account] == nil {
				return gameplay.ErrUnionParticipants
			}
		}
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("evergrande rank owner changed")
		}
		data, er = m.Context.Engine.LocalEvergrandeRank(rs[world], rs[unionAccount], rs[s.Account], rs, tid, op, obj)
		return er
	})
	if gameplay.IsRefusal(err) {
		return bad(err.Error())
	}
	if err != nil {
		return message.Result{}, err
	}
	for account := range rs {
		if account != world && account != unionAccount {
			m.Context.MarkChanged(account)
		}
	}
	changed, err := rs[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: changed}}, nil
}
