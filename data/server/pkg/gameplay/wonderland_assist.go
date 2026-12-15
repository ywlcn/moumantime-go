package gameplay

import (
	"shiguang/pkg/storage"
)

type WonderlandAssistQuota struct{ Day, Invited, Helped int64 }
type WonderlandSupport struct {
	Roles map[string]*storage.Role
	IDs   []int64
}
type WonderlandContribution struct{ Damage, Time int64 }

const wonderAssistKey = "wonderland:assist-quota:v1"

func (e *Engine) WonderlandAssistCounts(r *storage.Role) (*WonderlandAssistQuota, error) {
	q, err := readPrivate[*WonderlandAssistQuota](r, wonderAssistKey)
	if err != nil {
		return nil, err
	}
	day := (e.Sec() + 8*3600) / 86400
	if q == nil || q.Day != day {
		q = &WonderlandAssistQuota{Day: day}
	}
	if q.Invited < 0 || q.Invited > 3 || q.Helped < 0 || q.Helped > 1 {
		return nil, Deny("invalid wonderland assistance counters")
	}
	return q, nil
}
func (e *Engine) wonderSupporters(world, actor *storage.Role, support []WonderlandSupport) ([]*storage.Role, error) {
	if len(support) == 0 {
		return nil, nil
	}
	if len(support) != 1 || len(support[0].IDs) > 2 {
		return nil, Deny("invalid wonderland support")
	}
	s := support[0]
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	if len(s.IDs) > 0 && u.Union <= 0 {
		return nil, Deny("wonderland union assistance unavailable")
	}
	out := []*storage.Role{}
	seen := map[int64]bool{}
	for _, id := range s.IDs {
		if id <= 0 || id == actor.ID || seen[id] {
			return nil, Deny("invalid wonderland helper")
		}
		seen[id] = true
		var role *storage.Role
		for account, want := range accounts {
			if want == id {
				role = s.Roles[account]
				if role == nil {
					return nil, ErrUnionParticipants
				}
				if role.ID != id || role.Account != account {
					return nil, Deny("wonderland helper identity mismatch")
				}
			}
		}
		if role == nil {
			return nil, Deny("wonderland helper not participating")
		}
		other, er := readPrivate[*WonderlandUser](role, wonderUserKey)
		if er != nil {
			return nil, er
		}
		if other == nil || other.Period != u.Period || other.Group != u.Group {
			return nil, Deny("wonderland helper period mismatch")
		}
		quota, er := e.WonderlandAssistCounts(role)
		if er != nil {
			return nil, er
		}
		if quota.Invited >= 3 {
			return nil, Deny("wonderland helper invitation exhausted")
		}
		out = append(out, role)
	}
	return out, nil
}

func (e *Engine) wonderBattlePower(r *storage.Role) (int64, error) {
	team, err := e.FormationBattleTeam(r, 1)
	if err != nil {
		return 0, err
	}
	power := int64(0)
	for _, giant := range team.Giants {
		if giant.Power < 0 || power > 9007199254740991-giant.Power {
			return 0, Deny("wonderland helper power overflow")
		}
		power += giant.Power
	}
	// Zero is a valid display value; attack rejects zero damage separately.
	return power, nil
}

func (e *Engine) wonderApplyAssistedAttack(world, actor *storage.Role, guard *WonderlandGuardian, support []WonderlandSupport) (int64, error) {
	helpers, err := e.wonderSupporters(world, actor, support)
	if err != nil {
		return 0, err
	}
	quota, err := e.WonderlandAssistCounts(actor)
	if err != nil {
		return 0, err
	}
	if guard.Contributions == nil {
		guard.Contributions = map[int64]*WonderlandContribution{}
		if guard.Damage > 0 {
			guard.Contributions[guard.Finder] = &WonderlandContribution{Damage: guard.Damage, Time: guard.LastAttack}
		}
	}
	if guard.Finder != actor.ID {
		if len(helpers) > 0 || quota.Helped >= 1 {
			return 0, Deny("wonderland direct assistance exhausted")
		}
		u, er := readPrivate[*WonderlandUser](actor, wonderUserKey)
		if er != nil {
			return 0, er
		}
		if u.Union <= 0 {
			return 0, Deny("wonderland union assistance unavailable")
		}
		quota.Helped++
		if err = writePrivate(actor, wonderAssistKey, quota); err != nil {
			return 0, err
		}
	} else {
		if err = e.WonderlandRecoverItem(actor); err != nil {
			return 0, err
		}
		if old := guard.Contributions[actor.ID]; old != nil && old.Damage > 0 {
			if err = Spend(actor, 170120, 1); err != nil {
				return 0, err
			}
		}
	}
	participants := append([]*storage.Role{actor}, helpers...)
	total := int64(0)
	for _, r := range participants {
		if guard.Damage >= guard.HP {
			break
		}
		power, er := e.wonderParticipantPower(world, r)
		if er != nil {
			return 0, er
		}
		damage := min(power, guard.HP-guard.Damage)
		if damage <= 0 {
			return 0, Deny("wonderland zero attack")
		}
		if r.ID != actor.ID {
			q, er := e.WonderlandAssistCounts(r)
			if er != nil {
				return 0, er
			}
			if q.Invited >= 3 {
				return 0, Deny("wonderland helper invitation exhausted")
			}
			q.Invited++
			if er = writePrivate(r, wonderAssistKey, q); er != nil {
				return 0, er
			}
		}
		c := guard.Contributions[r.ID]
		if c == nil {
			c = &WonderlandContribution{}
			guard.Contributions[r.ID] = c
		}
		c.Damage += damage
		c.Time = e.Sec()
		guard.Damage += damage
		total += damage
	}
	return total, nil
}
