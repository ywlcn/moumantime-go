package progression

import (
	"errors"
	"shiguang/game/message"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) skyRepairPVPEntry(s *message.Session, q proto.Request, args gameconfig.Row, world string) (message.Result, error) {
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
		accounts, er := m.Context.Engine.JoyLifeCivilMountAccounts(shared, gameplay.Get(actor, 1061), 817)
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
		var showEnd bool
		var changed, notify []string
		var events []gameplay.JoyLifePVPEvent
		roles, er := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
			if rs[s.Account].ID != s.RoleID {
				return gameplay.Deny("joy life role mismatch")
			}
			current, inner := m.Context.Engine.JoyLifeCivilMountAccounts(rs[world], gameplay.Get(rs[s.Account], 1061), 817)
			if inner != nil {
				return inner
			}
			for _, account := range current {
				if rs[account] == nil {
					return retry
				}
			}
			out, changed, notify, events, inner = m.Context.Engine.JoyLifeSkyPVPLifecycleCommand(rs[world], rs[s.Account], rs, op, args)
			if inner == nil && op == "enterPvp" {
				showEnd, inner = m.Context.Engine.JoyLifeSkyPVPEndPending(rs[world], rs[s.Account])
			}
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
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214193, Data: &gameplay.JoyLifeCivilMountPush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Player: r.ID, ActivityID: 817}})
		}
		for _, account := range notify {
			r := roles[account]
			m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: 214181, Data: &gameplay.JoyLifeSkyGovernancePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Camp: gameconfig.Number(out.(map[string]any)["camp"].(map[string]any)["campId"])}})
		}
		for _, event := range events {
			for _, account := range event.Accounts {
				r := roles[account]
				m.Context.Enqueue(account, proto.Push{Sequence: -3, OpCode: event.Kind, Data: &gameplay.JoyLifeSkyPVPPlacePush{Engine: m.Context.Engine, World: world, Server: gameplay.Get(r, 1061), Audience: r.ID, Round: event.Round, Event: event}})
			}
		}
		result := message.Result{Response: proto.Response{Sequence: q.Sequence, Data: out}}
		if op == "enterPvp" {
			result.BeforeResponse = []proto.Push{{Sequence: -3, OpCode: 214179, Data: map[string]any{"activityData": map[string]any{"showEnd": showEnd}}}}
			if last, ok := out.(map[string]any)["lastAttack"].(map[string]any); ok && last != nil {
				result.BeforeResponse = append(result.BeforeResponse, proto.Push{Sequence: -3, OpCode: 214182, Data: last})
			}
			delete(out.(map[string]any), "lastAttack")
		}
		return result, nil
	}
	return message.Result{Response: proto.Refuse(q.Sequence, "joy life membership changed; retry")}, nil
}
