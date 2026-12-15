package user

import (
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
)

func (m *Module) withYouLogin(actor *storage.Role) (*storage.Role, any, error) {
	empty := map[string]any{"me": nil, "lover": nil}
	if m.Context.Engine == nil || gameplay.Get(actor, gameplay.Key(2004, 5026)) == 0 {
		return actor, empty, nil
	}
	world := gameplay.WithYouWorldAccount(gameplay.Get(actor, 1061))
	var data any
	rs, err := m.Context.Store.TransactionMany(map[string]func() *storage.Role{world: func() *storage.Role { return gameplay.WithYouWorldInitial(world) }, actor.Account: func() *storage.Role { return Initial(actor.Account) }}, func(rs map[string]*storage.Role) error {
		if err := m.Context.Engine.WithYouLoginProject(rs[world], rs[actor.Account]); err != nil {
			return err
		}
		var err error
		data, err = m.Context.Engine.WithYouSnapshot(rs[world], actor.ID)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return rs[actor.Account], data, nil
}
