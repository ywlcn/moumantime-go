package gameplay

import "shiguang/pkg/storage"

// Sign-in days and task points are server-owned. Daily task claims reset while
// accumulated points and sign-in/score rewards remain valid for this period.
func (e *Engine) prepareWeekCardTabs(r *storage.Role, p *ActivityProgress) {
	day := (e.Sec() + 28800) / 86400
	if p.Progress[1000] != day {
		p.Progress[1000] = day
		p.Progress[1001]++
		if e.activityOpen() {
			for id := int64(301); id <= 303; id++ {
				delete(p.Claim, objectiveKey(id, 0))
			}
		}
	}
	for id := int64(101); id <= 107; id++ {
		p.Progress[id] = p.Progress[1001]
	}
	for id := int64(201); id <= 203; id++ {
		p.Progress[id] = p.Progress[1002]
	}
}

func (e *Engine) claimWeekCardTabs(r *storage.Role, ids []int64, kind int64) (*Award, error) {
	d, err := e.genericDefinition(r, FreeWeekCardActivityID)
	if err != nil {
		return nil, err
	}
	p, err := e.activityProgress(r, d.ID)
	if err != nil {
		return nil, err
	}
	if kind == -1 {
		for _, id := range ids {
			if id < 301 || id > 303 {
				return nil, Deny("use weekly tab reward operation")
			}
		}
	} else {
		typ, mall := int64(26), "6"
		if kind == 3 {
			typ, mall = 16, "5"
		}
		for i := range d.Conditions {
			c := &d.Conditions[i]
			if c.Type != typ {
				continue
			}
			if p.Buys[mall] == 0 {
				c.Paid = nil
			}
			if objectiveValue(r, p, *c) >= c.Target && (!p.Claim[objectiveKey(c.ID, 0)] || len(c.Paid) > 0 && !p.Claim[objectiveKey(c.ID, 1)]) {
				ids = append(ids, c.ID)
			}
		}
	}
	before := int64(0)
	for id := int64(301); id <= 303; id++ {
		if p.Claim[objectiveKey(id, 0)] {
			before++
		}
	}
	a, err := e.claimGenericActivity(r, d, p, ids, kind != -1)
	if err != nil {
		return nil, err
	}
	after := int64(0)
	for id := int64(301); id <= 303; id++ {
		if p.Claim[objectiveKey(id, 0)] {
			after++
		}
	}
	p.Progress[1002] += (after - before) * 10
	if err = saveActivityProgress(r, d.ID, p); err != nil {
		return nil, err
	}
	return a, nil
}
