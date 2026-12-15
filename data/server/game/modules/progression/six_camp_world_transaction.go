package progression

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) sixCampWorldTransaction(world, account string, enabled bool, makers map[string]func() *storage.Role, run func(map[string]*storage.Role) error) (map[string]*storage.Role, error) {
	if !enabled {
		return m.Context.Store.TransactionMany(makers, run)
	}
	shared, err := m.Context.Store.LoadOrCreate(world, makers[world])
	if err != nil {
		return nil, err
	}
	actor, err := m.Context.Store.LoadOrCreate(account, makers[account])
	if err != nil {
		return nil, err
	}
	accounts, err := m.Context.Engine.SixCampTileAccounts(shared, actor.ID)
	if err != nil {
		return nil, err
	}
	for _, acc := range accounts {
		if acc != world {
			makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
		}
	}
	var broadcastCursor int64
	roles, err := m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		var cursorErr error
		broadcastCursor, cursorErr = gameplay.SixCampBroadcastCursor(rs[world])
		if cursorErr != nil {
			return cursorErr
		}
		current, er := m.Context.Engine.SixCampTileAccounts(rs[world], rs[account].ID)
		if er != nil {
			return er
		}
		for _, acc := range current {
			if rs[acc] == nil {
				return gameplay.Deny("six camp participants changed; retry")
			}
		}
		players := []*storage.Role{}
		for acc, r := range rs {
			if acc != world && acc != account {
				players = append(players, r)
			}
		}
		if er = m.Context.Engine.SixCampGroupClock(rs[world], rs[account], players); er != nil {
			return er
		}
		if er := run(rs); er != nil {
			return er
		}
		for acc, r := range rs {
			if acc != world {
				if er := m.Context.Engine.SixCampCommandProject(rs[world], r); er != nil {
					return er
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for acc, r := range roles {
		if acc != world {
			notices, er := gameplay.SixCampCapturePushes(roles[world], r.ID, broadcastCursor, world)
			if er != nil {
				return nil, er
			}
			for _, notice := range notices {
				m.Context.Enqueue(acc, proto.Push{Sequence: -3, OpCode: 10230005, Data: notice})
			}
			m.Context.MarkChanged(acc)
			if err = m.sixCampQueueMarches(roles[world], r, world); err != nil {
				return nil, err
			}
		}
	}
	return roles, nil
}
