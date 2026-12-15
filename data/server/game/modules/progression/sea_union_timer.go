package progression

import (
	"context"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func advanceSeaUnionTimer(ctx context.Context, c *message.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	snapshot, err := c.Store.LoadOrCreate(seaUnionAccount, seaUnionInitial)
	if err != nil {
		return err
	}
	unions, err := c.Store.LoadOrCreate(unionAccount, unionInitial)
	if err != nil {
		return err
	}
	needed, err := c.Engine.SeaUnionTimerNeeded(snapshot, unions)
	if err != nil || !needed {
		return err
	}
	var notices []gameplay.SeaUnionGuardNotice
	_, err = c.Store.TransactionMany(map[string]func() *storage.Role{seaUnionAccount: seaUnionInitial, unionAccount: unionInitial}, func(rs map[string]*storage.Role) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		before, err := gameplay.SeaUnionSnapshot(rs[seaUnionAccount])
		if err != nil {
			return err
		}
		if err = c.Engine.AdvanceSeaUnionFleets(rs[seaUnionAccount], rs[unionAccount]); err != nil {
			return err
		}
		notices, err = c.Engine.SeaUnionChanges(before, rs[seaUnionAccount], rs[unionAccount])
		return err
	})
	if err != nil {
		return err
	}
	for _, notice := range notices {
		c.Enqueue(notice.Account, proto.Push{Sequence: -3, OpCode: notice.OpCode, Data: notice.Data})
	}
	return nil
}
