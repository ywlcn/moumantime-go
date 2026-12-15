package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) wonderlandRankReward(s *message.Session, q proto.Request, world, op string) (message.Result, error) {
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid wonderland request")}, nil
	}
	obj, parseErr := message.Object(q.Data)
	if parseErr != nil {
		return bad()
	}
	field := "rankType"
	if op == "getRankReward" {
		field = "rankTid"
	}
	id, valid := message.Integer(obj["activityId"])
	tid, good := message.Integer(obj[field])
	if valid && good && id == 819 && tid == 1613 {
		return m.wonderlandBossReward(s, q, world, op, obj)
	}
	if !valid || !good || id != 819 || tid != 1610 && tid != 1611 {
		return bad()
	}
	for key, value := range obj {
		if key == "activityId" || key == field {
			continue
		}
		if key != "param" {
			return bad()
		}
		if value != nil && value != "" && value != "0" {
			n, ok := message.Integer(value)
			if !ok || n != 0 {
				return bad()
			}
		}
	}
	initialWorld := func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}
	actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
	if err != nil {
		return message.Result{}, err
	}
	if actor.ID != s.RoleID {
		return bad()
	}
	retry := errors.New("wonderland members changed")
	for attempt := 0; attempt < 16; attempt++ {
		shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
		if er != nil {
			return message.Result{}, er
		}
		accounts, er := m.Context.Engine.WonderlandRankAccounts(shared, actor)
		if er != nil {
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			return message.Result{}, er
		}
		makers := map[string]func() *storage.Role{world: initialWorld, s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }}
		for _, account := range accounts {
			if account == world {
				return bad()
			}
			makers[account] = func() *storage.Role { return m.Context.Initialize(account) }
		}
		var out any
		roles, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("wonderland role mismatch")
			}
			current, inner := m.Context.Engine.WonderlandRankAccounts(rs[world], rs[s.Account])
			if inner != nil {
				return inner
			}
			for _, account := range current {
				if rs[account] == nil {
					return retry
				}
			}
			out, inner = m.Context.Engine.WonderlandRankReward(rs[world], rs[s.Account], rs, tid, op != "rankState")
			return inner
		})
		if errors.Is(er, retry) {
			continue
		}
		if er != nil {
			if gameplay.IsRefusal(er) {
				return message.Result{Response: proto.Refuse(q.Sequence, er.Error())}, nil
			}
			return message.Result{}, er
		}
		m.Context.MarkChanged(s.Account)
		_ = roles
		if op == "getCommonRankReward" {
			out = map[string]any{"awardData": out}
		}
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "wonderland membership changed; retry")}, nil
}

func wonderlandRankRewardRequest(v any) bool {
	o, err := message.Object(v)
	if err != nil {
		return false
	}
	id, ok := message.Integer(o["activityId"])
	return ok && id == 819
}
