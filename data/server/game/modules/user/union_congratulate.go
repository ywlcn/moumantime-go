package user

import (
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func (m *Module) unionCongratulateLogin(actor *storage.Role) ([]proto.Push, error) {
	const world = "\x00system/unions"
	shared, err := m.Context.Store.LoadOrCreate(world, func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	})
	if err != nil {
		return nil, err
	}
	cards, got, viewed, err := m.Context.Engine.UnionCongratulateSnapshot(shared, actor)
	if err != nil {
		return nil, err
	}
	return []proto.Push{{Sequence: -3, OpCode: 611851, Data: map[string]any{"full": true, "cards": cards}}, {Sequence: -3, OpCode: 611852, Data: map[string]any{"full": true, "ids": got}}, {Sequence: -3, OpCode: 611853, Data: map[string]any{"full": true, "ids": viewed}}}, nil
}
