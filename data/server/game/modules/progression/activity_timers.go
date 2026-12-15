package progression

import (
	"context"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"shiguang/pkg/storage"
	"time"
)

const rocketWorldAccount = "\x00system/rocket-make-841"

func rocketTimerWorld(account string) *storage.Role {
	return &storage.Role{Account: account, ID: 9000000000841, Attributes: map[string]any{}}
}

// RunActivityTimers has one sequential worker and exits between transactions.
// The world is durable, so no in-memory registration is required after restart.
func RunActivityTimers(ctx context.Context, c *message.Context, report func(error)) {
	if c.Engine == nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		if c.Engine.ActivityRotationOpen(gameplay.RocketActivityID) {
			if err := advanceRocketTimer(ctx, c, rocketWorldAccount); err != nil && ctx.Err() == nil && report != nil {
				report(err)
			}
		}
		if c.Engine.ActivityRotationOpen(gameplay.JoyLifeActivityID) || c.Engine.ActivityRotationOpen(gameplay.JoyLifeCivilizationActivityID) || c.Engine.ActivityRotationOpen(gameplay.JoyLifeCivilizationAgainActivityID) {
			if err := advanceJoyLifePVPTimer(ctx, c, unionAccount); err != nil && ctx.Err() == nil && report != nil {
				report(err)
			}
		}
		if c.Engine.ActivityRotationOpen(gameplay.FourSeaActivityID) {
			if err := advanceSeaUnionTimer(ctx, c); err != nil && ctx.Err() == nil && report != nil {
				report(err)
			}
		}
		if err := advanceWonderlandBossTimer(ctx, c, unionAccount); err != nil && ctx.Err() == nil && report != nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func advanceRocketTimer(ctx context.Context, c *message.Context, world string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	initWorld := func() *storage.Role { return rocketTimerWorld(world) }
	snapshot, err := c.Store.LoadOrCreate(world, initWorld)
	if err != nil {
		return err
	}
	jobs, err := c.Engine.RocketFlightJobs(snapshot)
	if err != nil {
		return err
	}
	// Bound each turn; the next scan resumes unfinished durable jobs.
	if len(jobs) > 64 {
		jobs = jobs[:64]
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ownerInit := func() *storage.Role { return c.Initialize(job.OwnerAccount) }
		owner, er := c.Store.LoadOrCreate(job.OwnerAccount, ownerInit)
		if er != nil {
			return er
		}
		scope := gameplay.RocketFlightScope(job, owner)
		changed := false
		_, er = c.Store.TransactionMany(map[string]func() *storage.Role{
			world: initWorld, job.OwnerAccount: ownerInit, scope: func() *storage.Role { return gameplay.ChatInitial(scope) },
		}, func(rs map[string]*storage.Role) error {
			var x error
			changed, x = c.Engine.AdvanceRocketFlight(rs[world], rs[job.OwnerAccount], rs[scope], job.ID)
			return x
		})
		if er != nil {
			return er
		}
		if changed {
			c.MarkChanged(job.OwnerAccount)
			for _, a := range job.Observers {
				c.MarkChanged(a)
			}
		}
	}
	return nil
}
