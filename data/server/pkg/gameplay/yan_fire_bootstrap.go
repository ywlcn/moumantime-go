package gameplay

import "shiguang/pkg/storage"

// Local copper-funded battle orders. Entitlements and receipts use the same
// durable activity framework as other events; client triggers cannot add kills.
func YanFireFundDefinition() ActivityDefinition {
	return activityDefinitionByID(813)
}
func yanFireRecordKills(b *YanFireBattle, role, count int64) {
	c := yanFireCombat(b)
	if c.Kills == nil {
		c.Kills = map[int64]int64{}
	}
	c.Kills[role] += count
}
func (e *Engine) yanFireFundProject(actor *storage.Role, b *YanFireBattle) error {
	p, err := e.activityProgress(actor, 813)
	if err != nil {
		return err
	}
	p.Progress[1] = yanFireCombat(b).Kills[actor.ID]
	if err = saveActivityProgress(actor, 813, p); err != nil {
		return err
	}
	e.projectGenericActivity(actor, YanFireFundDefinition(), p)
	return nil
}
