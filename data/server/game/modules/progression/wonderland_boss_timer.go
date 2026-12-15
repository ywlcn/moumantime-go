package progression

import (
	"context"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func advanceWonderlandBossTimer(ctx context.Context, c *message.Context, world string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	initial := func() *storage.Role {
		return &storage.Role{ID: 9000000000003, Account: world, Attributes: map[string]any{}}
	}
	snapshot, err := c.Store.LoadOrCreate(world, initial)
	if err != nil {
		return err
	}
	needed, err := c.Engine.WonderlandBossTimerNeeded(snapshot)
	if err != nil || !needed {
		return err
	}
	var notices map[string][]*gameplay.WonderlandRealtimePush
	_, err = c.Store.TransactionMany(map[string]func() *storage.Role{world: initial}, func(rs map[string]*storage.Role) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		notices, err = c.Engine.WonderlandBossAdvance(rs[world])
		return err
	})
	if err != nil {
		return err
	}
	for account, pushes := range notices {
		for _, push := range pushes {
			c.Enqueue(account, proto.Push{Sequence: -3, OpCode: push.OpCode, Data: push})
		}
	}
	return nil
}
