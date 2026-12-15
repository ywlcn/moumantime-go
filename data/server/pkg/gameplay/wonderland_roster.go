package gameplay

import (
	"fmt"
	"shiguang/pkg/storage"
	"sort"
)

func (e *Engine) WonderlandRosterAccounts(world, actor *storage.Role) (map[string]int64, error) {
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	p, end, _ := e.activityPeriod()
	if u == nil || !u.Entered || u.Period != p || Get(actor, Key(2004, 6160)) == 0 || e.Sec() < p+86400 || e.Sec() >= end {
		return nil, Deny("wonderland roster unavailable")
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return nil, err
	}
	if book == nil || book.Period != p || book.Groups[u.Group] == nil {
		return nil, Deny("wonderland group unavailable")
	}
	g := book.Groups[u.Group]
	if g.Members[actor.ID] != actor.Account {
		return nil, Deny("wonderland participant identity mismatch")
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	if u.Union == 0 {
		if guild != nil || u.Group != fmt.Sprintf("p:%d", actor.ID) {
			return nil, Deny("wonderland membership changed")
		}
		return map[string]int64{actor.Account: actor.ID}, nil
	}
	if guild == nil || guild.ID != u.Union || guild.Members[actor.ID].Account != actor.Account {
		return nil, Deny("wonderland membership changed")
	}
	out := map[string]int64{}
	for id, account := range g.Members {
		if m, ok := guild.Members[id]; ok && m.Account == account {
			if id <= 0 || account == "" || account == world.Account || len(out) >= 4096 {
				return nil, Deny("invalid wonderland members")
			}
			out[account] = id
		}
	}
	return out, nil
}

func (e *Engine) WonderlandRoster(world, actor *storage.Role, roles map[string]*storage.Role, activity, union int64, ids []int64) (any, error) {
	if activity != 819 || union < 0 || len(ids) > 100 {
		return nil, Deny("invalid wonderland roster request")
	}
	_, end, _ := e.activityPeriod()
	if e.Sec() >= end {
		return e.wonderlandChampionRoster(world, actor, roles, union, ids)
	}
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return nil, err
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return nil, err
	}
	if union != 0 && union != u.Union {
		return nil, Deny("foreign wonderland union")
	}
	selected := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || selected[id] {
			return nil, Deny("invalid wonderland selected player")
		}
		selected[id] = true
	}
	unions, err := e.wonderlandUnions(world)
	if err != nil {
		return nil, err
	}
	guild := unions.ForRole(actor.ID)
	rows := []map[string]any{}
	for account, id := range accounts {
		r := roles[account]
		if r == nil {
			return nil, ErrUnionParticipants
		}
		if r.ID != id || r.Account != account {
			return nil, Deny("wonderland member identity mismatch")
		}
		if len(selected) > 0 && !selected[id] {
			continue
		}
		other, er := readPrivate[*WonderlandUser](r, wonderUserKey)
		if er != nil {
			return nil, er
		}
		if other == nil || other.Period != u.Period || other.Group != u.Group {
			continue
		}
		team, er := e.FormationBattleTeam(r, 1)
		if er != nil {
			return nil, er
		}
		power := int64(0)
		for _, giant := range team.Giants {
			if giant.Power < 0 || power > 9007199254740991-giant.Power {
				return nil, Deny("wonderland power overflow")
			}
			power += giant.Power
		}
		power, er = e.wonderParticipantPower(world, r)
		if er != nil {
			return nil, er
		}
		donation, er := e.wonderDonationState(r)
		if er != nil {
			return nil, er
		}
		job := int64(0)
		if guild != nil {
			job = guild.Members[id].Job
		}
		quota, er := e.WonderlandAssistCounts(r)
		if er != nil {
			return nil, er
		}
		rows = append(rows, map[string]any{"donateNum": donation.Total, "userId": id, "power": power, "pos": job, "score": int64(0), "canPveInviteNum": 3 - quota.Invited})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["userId"].(int64) < rows[j]["userId"].(int64) })
	return map[string]any{"userData": rows}, nil
}
