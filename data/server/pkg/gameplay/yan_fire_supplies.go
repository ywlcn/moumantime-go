package gameplay

import "shiguang/pkg/storage"

const yanFireSuppliesKey = "yanFire:supplies:v1"

type YanFireSupplies struct {
	Period, Escrow int64
	Enabled        bool
	Records        []map[string]any
}

func (e *Engine) yanFireSupplies(actor *storage.Role) (*YanFireSupplies, error) {
	w, err := readPrivate[*YanFireSupplies](actor, yanFireSuppliesKey)
	if err != nil {
		return nil, err
	}
	period, _, _ := e.activityPeriod()
	if w == nil {
		w = &YanFireSupplies{Period: period, Records: []map[string]any{}}
	}
	if w.Period != period {
		w.Period = period
		w.Enabled = false
	}
	return w, nil
}
func (e *Engine) yanFireSuppliesProject(actor *storage.Role) error {
	w, err := e.yanFireSupplies(actor)
	if err != nil {
		return err
	}
	actor.Set(62195, w.Enabled)
	actor.Set(63195, w.Escrow)
	return writePrivate(actor, yanFireSuppliesKey, w)
}

// Escrow is only consumed for an actual, already validated recruitment deficit.
func (e *Engine) yanFireSupplyDeficit(actor *storage.Role, p *YanFirePlayer, need int64) error {
	if need <= p.Reserve {
		return nil
	}
	w, err := e.yanFireSupplies(actor)
	if err != nil {
		return err
	}
	count := (need - p.Reserve + 99) / 100
	if !w.Enabled || count > w.Escrow {
		return Deny("insufficient reserves and deposited cavalry tokens")
	}
	added := min(p.ReserveCap-p.Reserve, count*100)
	if added <= 0 || p.Reserve+added < need {
		return Deny("recruitment exceeds reserve capacity")
	}
	w.Escrow -= count
	p.Reserve += added
	w.Records = append(w.Records, map[string]any{"time": e.Sec(), "summonCount": added, "costCount": count})
	if len(w.Records) > 100 {
		w.Records = w.Records[len(w.Records)-100:]
	}
	return writePrivate(actor, yanFireSuppliesKey, w)
}
func (e *Engine) YanFireSuppliesCommand(shared, actor *storage.Role, op string, id, count int64, enabled bool) (any, error) {
	if id != 813 || Get(actor, Key(2004, 5038)) == 0 {
		return nil, Deny("yan fire supplies unavailable")
	}
	w, err := e.yanFireSupplies(actor)
	if err != nil {
		return nil, err
	}
	var out any
	if op == "getUseItemRecord" {
		out = map[string]any{"recordList": w.Records}
	} else if op == "backAutoUseItem" {
		if w.Escrow <= 0 {
			return nil, Deny("no deposited tokens to return")
		}
		current := Get(actor, Key(13005, 161002))
		if current < 0 || current > 9007199254740991-w.Escrow {
			return nil, Deny("returned token overflow")
		}
		actor.Set(Key(13005, 161002), current+w.Escrow)
		award := NewAward()
		award.IDs = append(award.IDs, Key(13005, 161002))
		award.Counts = append(award.Counts, w.Escrow)
		w.Escrow = 0
		out = award
	} else {
		if _, err = e.YanFireBattleCommand(shared, actor, "ping", YanFireBattleArgs{ActivityID: id}); err != nil {
			return nil, err
		}
		w, err = e.yanFireSupplies(actor)
		if err != nil {
			return nil, err
		}
		roster, err := e.yanFireWorld(shared)
		if err != nil {
			return nil, err
		}
		b, err := e.yanFireBattle(shared, roster.Period)
		if err != nil {
			return nil, err
		}
		p := b.Players[actor.Account]
		if p == nil || p.Entered == 0 || e.Sec() < b.Period+34*3600 || e.Sec() >= b.Period+106*3600 {
			return nil, Deny("supply deposit or consumption outside battle")
		}
		if count < 0 || count > 100000 {
			return nil, Deny("invalid token count")
		}
		switch op {
		case "autoUseItem":
			if w.Escrow > 100000-count {
				return nil, Deny("token deposit limit")
			}
			if count > 0 {
				if err = Spend(actor, 161002, count); err != nil {
					return nil, err
				}
				w.Escrow += count
			}
			w.Enabled = enabled
			out = map[string]any{"autoUseItem": w.Enabled, "count": w.Escrow}
		case "useCavalryItem":
			room := p.ReserveCap - p.Reserve
			if count <= 0 || room <= 0 || count > (room+99)/100 {
				return nil, Deny("no capacity for requested tokens")
			}
			if err = Spend(actor, 161002, count); err != nil {
				return nil, err
			}
			added := min(room, count*100)
			p.Reserve += added
			e.yanFireBattleProject(actor, p)
			out = map[string]any{"reserve": p.Reserve, "added": added}
		default:
			return nil, Deny("unknown supply operation")
		}
		if err = writePrivate(shared, yanFireBattleKey, b); err != nil {
			return nil, err
		}
	}
	if err = writePrivate(actor, yanFireSuppliesKey, w); err != nil {
		return nil, err
	}
	if err = e.yanFireSuppliesProject(actor); err != nil {
		return nil, err
	}
	return out, nil
}
