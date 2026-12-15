package gameplay

import (
	"shiguang/pkg/storage"
)

const wonderWorshipKey = "wonderland:worship:v1"

type wonderWorshipReceipt struct {
	Period, Player, Server, Champion, Amount int64
	Account                                  string
}

func (e *Engine) WonderlandWorshipProject(r *storage.Role) error {
	x, err := readPrivate[*wonderWorshipReceipt](r, wonderWorshipKey)
	if err != nil {
		return err
	}
	p, _, _ := e.activityPeriod()
	value := int64(0)
	if x != nil {
		if x.Player != r.ID || x.Account != r.Account {
			return Deny("wonderland worship receipt identity mismatch")
		}
		if x.Period == p && x.Server == Get(r, 1061) {
			value = 819
		}
	}
	r.Set(5314, value)
	return nil
}
func (e *Engine) WonderlandWorshipAck(r *storage.Role, value int64) error {
	if err := e.WonderlandWorshipProject(r); err != nil {
		return err
	}
	if value != 819 || Get(r, 5314) != 819 {
		return Deny("wonderland worship acknowledgement unavailable")
	}
	return nil
}
func (e *Engine) WonderlandWorship(world, actor *storage.Role, roles map[string]*storage.Role) (any, error) {
	p, end, show := e.activityPeriod()
	if e.Sec() < end || e.Sec() >= show {
		return nil, Deny("wonderland worship unavailable")
	}
	f, err := e.wonderRanks(world, actor, roles)
	if err != nil {
		return nil, err
	}
	if len(f.Union) == 0 || f.Union[0].ID <= 0 || f.Union[0].Value <= 0 || len(f.Members[f.Union[0].ID]) == 0 {
		return nil, Deny("wonderland champion unavailable")
	}
	x, err := readPrivate[*wonderWorshipReceipt](actor, wonderWorshipKey)
	if err != nil {
		return nil, err
	}
	if x != nil {
		if x.Player != actor.ID || x.Account != actor.Account {
			return nil, Deny("wonderland worship identity mismatch")
		}
		if x.Period == p {
			return nil, Deny("wonderland already worshipped")
		}
	}
	award := NewAward()
	if err = e.Grant(actor, award, 101000, 1); err != nil {
		return nil, err
	}
	if err = writePrivate(actor, wonderWorshipKey, &wonderWorshipReceipt{Period: p, Player: actor.ID, Account: actor.Account, Server: Get(actor, 1061), Champion: f.Union[0].ID, Amount: 1}); err != nil {
		return nil, err
	}
	actor.Set(5314, 819)
	return award, nil
}
