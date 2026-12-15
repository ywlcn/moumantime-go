package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func joyLifeRankRewardRequest(data any) bool {
	obj, err := message.Object(data)
	if err != nil {
		return false
	}
	id, ok := message.Integer(obj["activityId"])
	return ok && id == 814
}
func (m *Module) joyLifeRankRequest(s *message.Session, q proto.Request, world, op string) (message.Result, error) {
	obj, err := message.Object(q.Data)
	if err != nil {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life rank")}, nil
	}
	field := "rankTid"
	if op == "rankState" || op == "getCommonRankReward" || op == "list" {
		field = "rankType"
	}
	kind, valid := message.Integer(obj[field])
	count := int64(100)
	for key, value := range obj {
		switch key {
		case "activityId", field:
		case "count":
			if op != "getRank" {
				valid = false
			} else {
				var ok bool
				count, ok = message.Integer(value)
				valid = valid && ok
			}
		case "param", "bigRankType":
			if value != nil {
				v, ok := message.Integer(value)
				valid = valid && ok && v == 0
			}
		default:
			valid = false
		}
	}
	if !valid || (kind != 1201 && kind != 1204 && kind != 1205) || count < 1 || count > 200 {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life rank fields")}, nil
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	var participants []*storage.Role
	if kind == 1201 {
		participants, err = m.Context.Store.RankingFactParticipants(gameplay.Get(actor, 1061), m.Context.Engine.RankingActivityPeriod(), []string{"joy-life:practice:v1"})
		if err != nil {
			return message.Result{}, err
		}
	}
	var out any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}, func(rs map[string]*storage.Role) error {
		if rs[s.Account].ID != s.RoleID {
			return gameplay.Deny("joy life rank role mismatch")
		}
		var er error
		out, er = m.Context.Engine.JoyLifeRankCommand(rs[world], rs[s.Account], participants, kind, count, op)
		return er
	})
	if gameplay.IsRefusal(err) {
		return message.Result{Response: proto.Refuse(q.Sequence, err.Error())}, nil
	}
	if err != nil {
		return message.Result{}, err
	}
	changed, err := rs[s.Account].Snapshot()
	if err != nil {
		return message.Result{}, err
	}
	m.Context.MarkChanged(s.Account)
	return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out, Changed: changed}}, nil
}
