package progression

import (
	"context"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"shiguang/proto"
)

func advanceJoyLifePVPTimer(ctx context.Context, c *message.Context, world string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	initial := func() *storage.Role { r := unionInitial(); r.Account = world; return r }
	snapshot, err := c.Store.LoadOrCreate(world, initial)
	if err != nil {
		return err
	}
	jobs, err := c.Engine.JoyLifePVPTimerJobs(snapshot)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if err = ctx.Err(); err != nil {
			return err
		}
		var deliveries []gameplay.JoyLifePVPTimerDelivery
		_, err = c.Store.TransactionIfChanged(world, initial, func(r *storage.Role) error {
			var er error
			deliveries, er = c.Engine.AdvanceJoyLifePVPTimer(r, job)
			return er
		})
		if err != nil {
			return err
		}
		for _, delivery := range deliveries {
			event := delivery.Event
			var data any = &gameplay.JoyLifePVPPlacePush{Engine: c.Engine, World: world, Server: job.Server, Audience: delivery.Audience, Round: event.Round, Event: event}
			if job.Activity == 816 {
				data = &gameplay.JoyLifeCivilPVPPlacePush{Engine: c.Engine, World: world, Server: job.Server, Audience: delivery.Audience, Round: event.Round, Event: event}
			} else if job.Activity == 817 {
				data = &gameplay.JoyLifeSkyPVPPlacePush{Engine: c.Engine, World: world, Server: job.Server, Audience: delivery.Audience, Round: event.Round, Event: event}
			}
			c.Enqueue(delivery.Account, proto.Push{Sequence: -3, OpCode: event.Kind, Data: data})
		}
	}
	return nil
}
