package gameplay

import "shiguang/pkg/storage"

type ActivityRechargeScope struct{ Server, Period, Union int64 }

func (e *Engine) ActivityRechargeScope(r *storage.Role) (ActivityRechargeScope, error) {
	p, err := e.activityProgress(r, 802)
	if err != nil {
		return ActivityRechargeScope{}, err
	}
	if !e.activityOpen() || p.Union <= 0 {
		return ActivityRechargeScope{}, nil
	}
	return ActivityRechargeScope{Get(r, 1061), p.Period, p.Union}, nil
}

func (e *Engine) ApplyActivityRechargeCount(r *storage.Role, scope ActivityRechargeScope, others int64) error {
	current, err := e.ActivityRechargeScope(r)
	if err != nil {
		return err
	}
	if current != scope {
		return Deny("activity union changed; retry claim")
	}
	if scope.Union <= 0 {
		return nil
	}
	d, err := e.genericDefinition(r, 802)
	if err != nil {
		return err
	}
	p, err := e.activityProgress(r, 802)
	if err != nil {
		return err
	}
	if p.Joined && p.Recharge > 0 {
		others++
	}
	for _, c := range d.Conditions {
		if c.Type == 1 {
			p.Progress[c.ID] = others
		}
	}
	return saveActivityProgress(r, 802, p)
}
