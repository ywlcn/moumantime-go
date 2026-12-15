package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerJoyLifeGovernance(reg *message.Registry, world string) {
	for _, op := range []string{"getCampServer", "getCampUserList", "appointMinorUser", "markPlace"} {
		reg.Register("joyLife", op, func(s *message.Session, q proto.Request) (message.Result, error) {
			fields := []string{"activityId"}
			if op == "markPlace" {
				fields = append(fields, "placeId")
			}
			if op == "appointMinorUser" {
				fields = append(fields, "minorUserId")
			}
			bad := func() (message.Result, error) {
				return message.Result{Response: proto.Refuse(q.Sequence, "invalid joy life mount request")}, nil
			}
			obj, err := egyptRequest(q, fields...)
			if err != nil {
				return bad()
			}
			args := gameconfig.Row{}
			for _, key := range fields {
				v, ok := message.Integer(obj[key])
				if !ok || v < 0 || (key != "minorUserId" && v == 0) || v > 9007199254740991 {
					return bad()
				}
				args[key] = v
			}
			if args.N("activityId") == 817 {
				return m.skyRepairGovernance(s, q, args, world)
			}
			if args.N("activityId") == 816 {
				return m.civilizationGovernance(s, q, args, world)
			}
			if args.N("activityId") != 814 {
				return bad()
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
			retry := errors.New("mount members changed")
			for attempt := 0; attempt < 16; attempt++ {
				shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
				if er != nil {
					return message.Result{}, er
				}
				accounts, er := m.Context.Engine.JoyLifeMountAccounts(shared, gameplay.Get(actor, 1061))
				if er != nil {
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
				var changed, notify []string
				var events []gameplay.JoyLifePVPEvent
				roles, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
					if rs[s.Account].ID != s.RoleID {
						return gameplay.Deny("joy life role mismatch")
					}
					current, inner := m.Context.Engine.JoyLifeMountAccounts(rs[world], gameplay.Get(rs[s.Account], 1061))
					if inner != nil {
						return inner
					}
					for _, account := range current {
						if rs[account] == nil {
							return retry
						}
					}
					out, changed, notify, events, inner = m.Context.Engine.JoyLifeGovernanceWithNotice(rs[world], rs[s.Account], rs, op, args)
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
				for _, account := range changed {
					r := roles[account]
					m.Context.MarkChanged(account)
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeMountPush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Player: r.ID}})
				}
				for _, account := range notify {
					r := roles[account]
					m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214181, Data: &gameplay.JoyLifeGovernancePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Camp: gameconfig.Number(out.(map[string]any)["camp"].(map[string]any)["campId"])}})
				}
				m.enqueueJoyGovernanceNotices(world, args.N("activityId"), roles, events)
				return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
			}
			return message.Result{Response: proto.Refuse(q.Sequence, "joy life membership changed; retry")}, nil
		})
	}
}

func (m *Module) civilizationGovernance(s *message.Session, q proto.Request, args gameconfig.Row, world string) (message.Result, error) {
	op := q.Operation
	bad := func() (message.Result, error) {
		return message.Result{Response: proto.Refuse(q.Sequence, "invalid civilization governance request")}, nil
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
	retry := errors.New("mount members changed")
	for attempt := 0; attempt < 16; attempt++ {
		shared, er := m.Context.Store.LoadOrCreate(world, initialWorld)
		if er != nil {
			return message.Result{}, er
		}
		accounts, er := m.Context.Engine.JoyLifeCivilMountAccounts(shared, gameplay.Get(actor, 1061))
		if er != nil {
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
		var changed, notify []string
		var events []gameplay.JoyLifePVPEvent
		roles, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("joy life role mismatch")
			}
			current, inner := m.Context.Engine.JoyLifeCivilMountAccounts(rs[world], gameplay.Get(rs[s.Account], 1061))
			if inner != nil {
				return inner
			}
			for _, account := range current {
				if rs[account] == nil {
					return retry
				}
			}
			out, changed, notify, events, inner = m.Context.Engine.JoyLifeGovernanceWithNotice(rs[world], rs[s.Account], rs, op, args)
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
		for _, account := range changed {
			r := roles[account]
			m.Context.MarkChanged(account)
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeCivilMountPush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Player: r.ID}})
		}
		for _, account := range notify {
			r := roles[account]
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214181, Data: &gameplay.JoyLifeCivilGovernancePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Camp: gameconfig.Number(out.(map[string]any)["camp"].(map[string]any)["campId"])}})
		}
		m.enqueueJoyGovernanceNotices(world, args.N("activityId"), roles, events)
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "joy life membership changed; retry")}, nil
}
