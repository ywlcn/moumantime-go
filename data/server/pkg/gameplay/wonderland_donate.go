package gameplay

import (
	"shiguang/pkg/storage"
)

const wonderDonateKey = "wonderland:donate:v1"

type wonderDonateReceipt struct {
	Period, Player, Server, Day, Used, Total, Exp, Reward, Seq, LastNum, LastExp, LastAward int64
	Account                                                                                 string
}

func (e *Engine) wonderDonationState(r *storage.Role) (*wonderDonateReceipt, error) {
	p, _, _ := e.activityPeriod()
	x, err := readPrivate[*wonderDonateReceipt](r, wonderDonateKey)
	if err != nil {
		return nil, err
	}
	if x != nil && (x.Player != r.ID || x.Account != r.Account) {
		return nil, Deny("wonderland donation identity mismatch")
	}
	if x == nil || x.Period != p {
		x = &wonderDonateReceipt{Period: p, Player: r.ID, Account: r.Account, Server: Get(r, 1061)}
	}
	if x.Server != Get(r, 1061) || x.Total < 0 || x.Total > 1000000 || x.Used < 0 || x.Used > 3 {
		return nil, Deny("wonderland donation state invalid")
	}
	if x.Seq < 0 || x.Seq > x.Total || x.Exp < x.Total || x.Exp > 100*x.Total || x.Reward < x.Total || x.Reward > 2*x.Total || x.Used > x.Total || x.LastNum < 0 || x.LastNum > 100 || x.LastExp < x.LastNum || x.LastExp > 100*x.LastNum || x.LastAward < x.LastNum || x.LastAward > 2*x.LastNum || (x.Total > 0 && (x.Seq == 0 || x.LastNum == 0)) {
		return nil, Deny("wonderland donation receipt inconsistent")
	}
	day := e.Sec() / 86400
	if x.Day != day {
		x.Day = day
		x.Used = 0
	}
	return x, nil
}
func (e *Engine) wonderBoatLevel(exp int64) (int64, int64, error) {
	if exp < 0 {
		return 0, 0, Deny("invalid boat experience")
	}
	level, max := int64(1), int64(0)
	for id := int64(1); id <= 25; id++ {
		row := e.Config.Get("WonderlandBoat", 251000+id)
		if row == nil || row.N("activity_type") != 251 || row.N("id") != id {
			return 0, 0, Deny("boat configuration unavailable")
		}
		threshold := row.N("exp")
		if id == 25 {
			if threshold != 0 || exp > max {
				return 0, 0, Deny("invalid boat experience")
			}
			break
		}
		if threshold <= max {
			return 0, 0, Deny("invalid boat threshold")
		}
		max = threshold
		if exp >= threshold {
			level = id + 1
		}
	}
	return level, max, nil
}

// The established level-one power remains the baseline. Use exact integer
// relative scaling; quotient/remainder avoids overflowing base*rate.
func (e *Engine) wonderBoatScale(base, level int64) (int64, error) {
	if base < 0 || base > 9007199254740991 || level < 1 || level > 25 {
		return 0, Deny("invalid boat power")
	}
	first, row := e.Config.Get("WonderlandBoat", 251001), e.Config.Get("WonderlandBoat", 251000+level)
	if first == nil || row == nil {
		return 0, Deny("boat power configuration unavailable")
	}
	a, b := first.N("powerIncrease"), row.N("powerIncrease")
	if a < 0 || b < a || b > 1000000 {
		return 0, Deny("invalid boat power rate")
	}
	den, rate := 1000+a, 1000+b
	q, r := base/den, base%den
	if q > 9007199254740991/rate {
		return 0, Deny("boat power overflow")
	}
	result, tail := q*rate, r*rate/den
	if result > 9007199254740991-tail {
		return 0, Deny("boat power overflow")
	}
	return result + tail, nil
}
func (e *Engine) wonderParticipantPower(world, r *storage.Role) (int64, error) {
	base, err := e.wonderBattlePower(r)
	if err != nil {
		return 0, err
	}
	u, err := readPrivate[*WonderlandUser](r, wonderUserKey)
	if err != nil {
		return 0, err
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return 0, err
	}
	if u == nil || book == nil || book.Period != u.Period || book.Groups[u.Group] == nil || book.Groups[u.Group].Members[r.ID] != r.Account {
		return 0, Deny("boat power participant unavailable")
	}
	return e.wonderBoatScale(base, book.Groups[u.Group].Level)
}
func (e *Engine) WonderlandDonate(world, actor *storage.Role, roles map[string]*storage.Role, num int64) (any, map[string]any, error) {
	fail := func(err error) (any, map[string]any, error) { return nil, nil, err }
	if num < 1 || num > 100 {
		return fail(Deny("invalid donation quantity"))
	}
	if _, err := e.WonderlandIslandList(world, actor, 819); err != nil {
		return fail(err)
	}
	accounts, err := e.WonderlandRosterAccounts(world, actor)
	if err != nil {
		return fail(err)
	}
	for account, id := range accounts {
		r := roles[account]
		if r == nil {
			return fail(ErrUnionParticipants)
		}
		if r.ID != id || r.Account != account || Get(r, 1061) != Get(actor, 1061) {
			return fail(Deny("donation member identity or server mismatch"))
		}
	}
	u, err := readPrivate[*WonderlandUser](actor, wonderUserKey)
	if err != nil {
		return fail(err)
	}
	book, err := readPrivate[*WonderlandWorld](world, wonderWorldKey)
	if err != nil {
		return fail(err)
	}
	g := book.Groups[u.Group]
	level, max, err := e.wonderBoatLevel(g.Exp)
	if err != nil {
		return fail(err)
	}
	if level != g.Level || g.Exp >= max || num > (max-g.Exp+99)/100 {
		return fail(Deny("boat donation unavailable"))
	}
	x, err := e.wonderDonationState(actor)
	if err != nil {
		return fail(err)
	}
	if x.Total > 1000000-num {
		return fail(Deny("donation lifetime limit"))
	}
	if err = Spend(actor, 170123, num); err != nil {
		return fail(err)
	}
	award := NewAward()
	flags := []int64{}
	reward := int64(0)
	for i := int64(0); i < num; i++ {
		amount, flag := int64(1), int64(0)
		if x.Used < 3 {
			amount = 2
			flag = 8
			x.Used++
		}
		if err = e.Grant(actor, award, 101000, amount); err != nil {
			return fail(err)
		}
		flags = append(flags, flag)
		reward += amount
	}
	add := min(num*100, max-g.Exp)
	g.Exp += add
	g.Level, _, err = e.wonderBoatLevel(g.Exp)
	if err != nil {
		return fail(err)
	}
	x.Total += num
	x.Exp += add
	x.Reward += reward
	x.Seq++
	x.LastNum = num
	x.LastExp = add
	x.LastAward = reward
	if err = writePrivate(actor, wonderDonateKey, x); err != nil {
		return fail(err)
	}
	if err = writePrivate(world, wonderWorldKey, book); err != nil {
		return fail(err)
	}
	views := map[string]any{}
	for account := range accounts {
		r := roles[account]
		other, er := readPrivate[*WonderlandUser](r, wonderUserKey)
		if er != nil {
			return fail(er)
		}
		if other == nil || !other.Entered {
			continue
		}
		out, er := e.WonderlandFoundation(world, r, "getUserData", 819)
		if er != nil {
			return fail(er)
		}
		views[account] = out.(map[string]any)["userData"]
	}
	roster, err := e.WonderlandRoster(world, actor, roles, 819, 0, nil)
	if err != nil {
		return fail(err)
	}
	return map[string]any{"userData": views[actor.Account], "unionUserData": roster.(map[string]any)["userData"], "awardData": map[string]any{"ids": award.IDs, "counts": award.Counts, "showFlag": flags}, "propNum": num, "addExp": add}, views, nil
}
