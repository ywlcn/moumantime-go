package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) registerMajorDailyWorld(reg *message.Registry, namespace string) {
	run := func(s *message.Session, claim bool) (map[string]any, string, []any, error) {
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return nil, "", nil, err
		}
		server := gameplay.Get(actor, 1061)
		if actor.ID != s.RoleID || actor.Account != s.Account || server <= 0 {
			return nil, "", nil, gameplay.Deny("major daily actor changed")
		}
		account := namespace
		if account == "" {
			account = gameplay.MajorBoardAccount(server)
		}
		inits := map[string]func() *storage.Role{s.Account: func() *storage.Role { return m.Context.Initialize(s.Account) }, account: func() *storage.Role {
			return &storage.Role{ID: 9000000000588, Account: account, Attributes: map[string]any{}}
		}}
		var data map[string]any
		var key string
		var dt []any
		_, err = m.Context.Store.TransactionMany(inits, func(rs map[string]*storage.Role) error {
			a := rs[s.Account]
			if a.ID != s.RoleID || a.Account != s.Account || gameplay.Get(a, 1061) != server {
				return gameplay.Deny("major daily identity changed")
			}
			var er error
			data, key, er = m.Context.Engine.MajorDaily(rs[account], a, claim)
			if er != nil {
				return er
			}
			dt, er = a.Snapshot()
			return er
		})
		return data, key, dt, err
	}
	reg.Register("majorPowers", "claimDailyReward", func(s *message.Session, q proto.Request) (message.Result, error) {
		refuse := func(reason string) (message.Result, error) {
			return message.Result{Response: proto.Refuse(q.Sequence, reason)}, nil
		}
		if q.Data != nil {
			obj, err := message.Object(q.Data)
			if err != nil || len(obj) != 0 {
				return refuse("invalid major daily arguments")
			}
		}
		data, _, dt, err := run(s, true)
		if gameplay.IsRefusal(err) {
			return refuse(err.Error())
		}
		if err != nil {
			return message.Result{}, err
		}
		m.Context.MarkChanged(s.Account)
		return message.Result{Response: proto.Response{Sequence: q.Sequence, Data: data, Changed: dt}}, nil
	})
	oldPoll := reg.PollPushes
	reg.PollPushes = func(s *message.Session) ([]proto.Push, error) {
		out := []proto.Push{}
		if oldPoll != nil {
			var err error
			out, err = oldPoll(s)
			if err != nil {
				return nil, err
			}
		}
		v := s.MajorView
		if v == nil || !v.DailyReady || !s.Authenticated || (s.CheckAuth != nil && !s.CheckAuth()) || v.Account != s.Account || v.RoleID != s.RoleID {
			return out, nil
		}
		// Avoid a write transaction for every heartbeat: world rollover/queue changes
		// alone can change the projection, while same-day unchanged heads are stable.
		actor, err := m.Context.Store.LoadOrCreate(s.Account, func() *storage.Role { return m.Context.Initialize(s.Account) })
		if err != nil {
			return nil, err
		}
		server := gameplay.Get(actor, 1061)
		if server != v.Server || actor.ID != s.RoleID || gameplay.Get(actor, gameplay.Key(2004, 5888)) == 0 {
			return out, nil
		}
		account := namespace
		if account == "" {
			account = gameplay.MajorBoardAccount(server)
		}
		w, err := m.Context.Store.LoadOrCreate(account, func() *storage.Role {
			return &storage.Role{ID: 9000000000588, Account: account, Attributes: map[string]any{}}
		})
		if err != nil {
			return nil, err
		}
		world, err := gameplay.ReadMajorWorld(w)
		if err != nil {
			return nil, err
		}
		b := world.Servers[server]
		day := (m.Context.Engine.Sec() + 28800) / 86400
		if b == nil {
			return out, nil
		}
		if b.Daily != nil && b.Daily.Day == day {
			p, key, er := gameplay.MajorDailyProjection(w, actor)
			if er != nil {
				return nil, er
			}
			return append(out, s.MajorDailyDiff(server, key, p)...), nil
		}
		p, key, _, err := run(s, false)
		if gameplay.IsRefusal(err) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		return append(out, s.MajorDailyDiff(server, key, p)...), nil
	}
}
