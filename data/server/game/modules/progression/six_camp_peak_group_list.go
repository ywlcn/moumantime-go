package progression

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
)

func (m *Module) sixCampPeakGroupList(world, account string, roleID int64, args gameconfig.Row) (any, error) {
	makers := map[string]func() *storage.Role{world: func() *storage.Role {
		return &storage.Role{ID: 9000000000611, Account: world, Attributes: map[string]any{}}
	}, account: func() *storage.Role { return m.Context.Initialize(account) }}
	shared, err := m.Context.Store.LoadOrCreate(world, makers[world])
	if err != nil {
		return nil, err
	}
	actor, err := m.Context.Store.LoadOrCreate(account, makers[account])
	if err != nil {
		return nil, err
	}
	if actor.ID != roleID {
		return nil, gameplay.Deny("peak role mismatch")
	}
	// Probe only cloned role snapshots; all persistence and ownership rechecks
	// occur below. Lock current leaders, not every member of every union.
	initial, err := m.Context.Engine.SixCampPeakGroupList(shared, actor, nil, args)
	if err != nil {
		return nil, err
	}
	unions, err := gameplay.ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	for _, raw := range initial.(map[string]any)["groupInfoList"].([]any) {
		g := unions.Guilds[gameconfig.Row(raw.(map[string]any)).N("unionId")]
		acc := g.Members[g.Leader].Account
		makers[acc] = func() *storage.Role { return m.Context.Initialize(acc) }
	}
	var data any
	_, err = m.Context.Store.TransactionMany(makers, func(rs map[string]*storage.Role) error {
		if rs[account].ID != roleID {
			return gameplay.Deny("peak role mismatch")
		}
		var er error
		data, er = m.Context.Engine.SixCampPeakGroupList(rs[world], rs[account], rs, args)
		return er
	})
	return data, err
}
