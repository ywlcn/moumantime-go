package user

import (
	"shiguang/pkg/storage"
)

// The original MUnionCelebration registers 611251 in onInit, before onLogin.
// This only loads committed celebrations; it never grants honor or unlocks 6112.
func (m *Module) unionHonorLoginSnapshot(actor *storage.Role) (any, error) {
	const world = "\x00system/unions"
	shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	})
	if err != nil {
		return nil, err
	}
	return m.Context.Engine.UnionHonorCelebrationPush(shared, actor)
}
