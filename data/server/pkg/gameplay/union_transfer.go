package gameplay

import "shiguang/pkg/storage"

type UnionTransfer struct {
	Source, ValidUntil int64
}

func (e *Engine) validateUnionTransfer(u *UnionRegistry, r *storage.Role, target *UnionData) error {
	source := u.ForRole(r.ID)
	if source == nil || target == nil || source.ID == target.ID || source.Leader == r.ID {
		return Deny("union transfer unavailable")
	}
	if Get(r, 7051) > e.Sec() || Get(r, 38051) > 0 && Get(r, 38051)+e.Config.Constants.N("UNION_TRANSFER_CD") > e.Sec() {
		return Deny("union transfer cooldown")
	}
	if len(target.Members) >= int(e.Config.Get("Union", target.Level).N("people_limit")) || target.NeedAge && Get(r, 1007) < target.RequireAge {
		return Deny("union transfer requirements incomplete")
	}
	return nil
}

func (e *Engine) unionTransfer(u *UnionRegistry, roles map[string]*storage.Role, r *storage.Role, op string, targetID int64) error {
	target := u.Guilds[targetID]
	if target == nil {
		return Deny("target union unavailable")
	}
	if op == "cancelTransfer" {
		if _, ok := target.Transfers[r.ID]; !ok {
			return Deny("transfer application not found")
		}
		delete(target.Transfers, r.ID)
		delete(target.Applications, r.ID)
		r.Set(39051, 0)
		for _, other := range u.Guilds {
			if until := other.Transfers[r.ID].ValidUntil; until > Get(r, 39051) && until > e.Sec() {
				r.Set(39051, until)
			}
		}
		return nil
	}
	if err := e.validateUnionTransfer(u, r, target); err != nil {
		return err
	}
	source := u.ForRole(r.ID)
	if op == "transfer" && !target.RandomJoin {
		if existing, ok := target.Transfers[r.ID]; ok && (existing.ValidUntil == 0 || existing.ValidUntil > e.Sec()) {
			return Deny("transfer already requested")
		}
		if target.Transfers == nil {
			target.Transfers = map[int64]UnionTransfer{}
		}
		if target.Applications == nil {
			target.Applications = map[int64]UnionMember{}
		}
		target.Transfers[r.ID] = UnionTransfer{Source: source.ID}
		target.Applications[r.ID] = UnionMember{ID: r.ID, Account: r.Account, Joined: e.Sec()}
		return nil
	}
	if op == "confirmTransfer" {
		a, ok := target.Transfers[r.ID]
		if !ok || a.Source != source.ID || a.ValidUntil <= e.Sec() {
			return Deny("transfer approval expired or absent")
		}
	}
	if err := e.SettleProduction(r); err != nil {
		return err
	}
	delete(source.Members, r.ID)
	target.Members[r.ID] = UnionMember{ID: r.ID, Account: r.Account, Job: 4, Joined: e.Sec()}
	for _, guild := range u.Guilds {
		delete(guild.Applications, r.ID)
		delete(guild.Transfers, r.ID)
	}
	r.Set(38051, e.Sec())
	r.Set(39051, 0)
	r.Set(45051, e.Sec())
	r.Set(8051, 0)
	e.pruneUnionAid(source, roles)
	return nil
}
