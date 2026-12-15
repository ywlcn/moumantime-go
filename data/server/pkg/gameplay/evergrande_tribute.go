package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

type EvergrandeTributeRules struct{ Begin, End int64 }

// EvergrandeBoundRules reads only a server-owned schedule. Requests cannot
// create a period or replace the historical membership snapshot.
func EvergrandeBoundRules(world *storage.Role) (EvergrandeHostingRules, error) {
	r, err := readPrivate[EvergrandeHostingRules](world, "evergrande:rules:865")
	if err != nil {
		return r, err
	}
	if r.ActivityID != EvergrandeActivityID || r.Begin <= 0 || r.End <= r.Begin {
		return r, Deny("evergrande schedule unavailable")
	}
	return r, nil
}

func (e *Engine) EvergrandeParticipants(unions, actor *storage.Role, rules EvergrandeHostingRules) ([]string, error) {
	g, err := e.evergrandeCutoffGuild(unions, actor, rules.Begin, rules.End)
	if err != nil {
		return nil, err
	}
	accounts := []string{}
	for _, member := range g.Members {
		accounts = append(accounts, member.Account)
	}
	sort.Strings(accounts)
	return accounts, nil
}

type evergrandeDonation struct {
	ID, Player, Item int64
	Received         map[int64]bool
}
type evergrandeTributeState struct {
	Begin, Serial, Exp int64
	Notices            []evergrandeDonation
	Counts             map[int64]map[int64]int64
	Received           map[int64]int64
	Claimed            map[int64]map[int64]bool
	Names              map[int64]string
}

func (e *Engine) evergrandeCutoffGuild(unions, actor *storage.Role, begin, end int64) (*UnionData, error) {
	if begin <= 0 || end <= begin || e.Sec() < begin || e.Sec() >= end || Get(actor, Key(2004, 6000)) == 0 {
		return nil, Deny("evergrande activity unavailable")
	}
	s, err := readPrivate[EvergrandeUnionSnapshot](unions, "evergrande:union-snapshot:865")
	if err != nil {
		return nil, err
	}
	if s.Begin != begin || s.LockedAt < begin || s.LockedAt > e.Sec() || s.LockedAt >= end {
		return nil, Deny("evergrande cutoff snapshot unavailable")
	}
	g := s.Registry.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account {
		return nil, Deny("evergrande cutoff membership required")
	}
	return g, nil
}

func (e *Engine) evergrandeTributeLevel(exp int64) int64 {
	level := int64(0)
	for _, row := range e.Config.Tables["EvergrandeTributeUpgrade"] {
		if row.N("upgrade_power") <= exp && row.N("lv") > level {
			level = row.N("lv")
		}
	}
	return level
}
func (e *Engine) evergrandeTributeHome(p evergrandeTributeState, id int64) map[string]any {
	list := []any{}
	for _, notice := range p.Notices {
		list = append(list, map[string]any{"tributeUid": notice.ID, "roleId": notice.Player, "tributeItem": notice.Item, "rev": notice.Received[id], "revCount": len(notice.Received)})
	}
	lv := e.evergrandeTributeLevel(p.Exp)
	can := false
	for step := int64(1); step <= lv; step++ {
		if !p.Claimed[id][step] {
			can = true
		}
	}
	return map[string]any{"lv": lv, "exp": p.Exp, "selfRevCount": p.Received[id], "canRevLvAward": can, "noticeInfo": list}
}
func (e *Engine) evergrandeTributeAward(r *storage.Role, award *Award, row gameconfig.Row, prefix string) error {
	ids, counts, weights := row.A(prefix+"_award"), row.A(prefix+"_award_count"), row.A(prefix+"_award_weight")
	if len(ids) == 0 || len(ids) != len(counts) || len(ids) != len(weights) {
		return Deny("invalid evergrande tribute reward configuration")
	}
	total := int64(0)
	for _, weight := range weights {
		w := gameconfig.Number(weight)
		if w <= 0 || w > 1000000000 {
			return Deny("invalid tribute weight")
		}
		total += w
	}
	pick, err := randomBelow(total)
	if err != nil {
		return err
	}
	for i, weight := range weights {
		w := gameconfig.Number(weight)
		if pick < w {
			return e.Grant(r, award, gameconfig.Number(ids[i]), gameconfig.Number(counts[i]))
		}
		pick -= w
	}
	return Deny("invalid tribute reward pool")
}

// EvergrandeTribute transacts world, cutoff registry and actor together. Rewards
// are derived from cfg556 and claim flags live beside the shared contribution.
func (e *Engine) EvergrandeTribute(world, unions, actor *storage.Role, rules EvergrandeTributeRules, op string, args gameconfig.Row) (any, error) {
	g, err := e.evergrandeCutoffGuild(unions, actor, rules.Begin, rules.End)
	if err != nil {
		return nil, err
	}
	if len(e.Config.Tables["EvergrandeTribute"]) == 0 || len(e.Config.Tables["EvergrandeTributeUpgrade"]) == 0 {
		return nil, Deny("evergrande tribute configuration unavailable")
	}
	if (op == "tribute" || op == "revTribute") && args.N("activityId") != EvergrandeActivityID {
		return nil, Deny("evergrande activity mismatch")
	}
	key := fmt.Sprintf("evergrande:tribute:865:%d", g.ID)
	p, err := readPrivate[evergrandeTributeState](world, key)
	if err != nil {
		return nil, err
	}
	if p.Begin != rules.Begin {
		p = evergrandeTributeState{Begin: rules.Begin}
	}
	if p.Counts == nil {
		p.Counts = map[int64]map[int64]int64{}
	}
	if p.Received == nil {
		p.Received = map[int64]int64{}
	}
	if p.Claimed == nil {
		p.Claimed = map[int64]map[int64]bool{}
	}
	if p.Names == nil {
		p.Names = map[int64]string{}
	}
	if p.Notices == nil {
		p.Notices = []evergrandeDonation{}
	}
	award := NewAward()
	var out any
	switch op {
	case "getUnionHomeInfo":
		out = e.evergrandeTributeHome(p, actor.ID)
	case "getTributeRecord":
		ids := []int64{}
		for id := range p.Counts {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		list := []any{}
		for _, id := range ids {
			list = append(list, map[string]any{"playerId": id, "nickName": p.Names[id], "tributeNum": p.Counts[id]})
		}
		out = map[string]any{"tributeRecordList": list}
	case "tribute":
		id, n := args.N("tributeItem"), args.N("count")
		row := e.Config.Get("EvergrandeTribute", id)
		if row == nil || n < 1 || n > e.Config.Get("Item", id).N("batch_use_limit") || len(p.Notices)+int(n) > 10000 {
			return nil, Deny("invalid tribute quantity or notice capacity")
		}
		if p.Counts[actor.ID] == nil {
			p.Counts[actor.ID] = map[int64]int64{}
		}
		p.Names[actor.ID], _ = actor.Attributes["7001"].(string)
		if err = Spend(actor, id, n); err != nil {
			return nil, err
		}
		for i := int64(0); i < n; i++ {
			if err = e.evergrandeTributeAward(actor, award, row, "use"); err != nil {
				return nil, err
			}
			p.Serial++
			p.Notices = append(p.Notices, evergrandeDonation{ID: p.Serial, Player: actor.ID, Item: id, Received: map[int64]bool{}})
		}
		p.Exp += row.N("use_power") * n
		p.Counts[actor.ID][id] += n
		out = map[string]any{"awardData": award}
	case "revTribute":
		uid := args.N("tributeUid")
		threshold := e.Config.Constants.N("EVERGRANDE_ALL_REV_TRIBUTE_COUNT")
		if uid < 0 || uid == 0 && (threshold <= 0 || p.Received[actor.ID] <= threshold) {
			return nil, Deny("one-click tribute collection locked")
		}
		selected := []int{}
		for i, n := range p.Notices {
			if (uid == 0 || uid == n.ID) && n.Player != actor.ID && !n.Received[actor.ID] {
				selected = append(selected, i)
			}
		}
		if len(selected) == 0 {
			return nil, Deny("tribute unavailable or already collected")
		}
		counts := map[int64]int64{}
		for _, index := range selected {
			notice := &p.Notices[index]
			row := e.Config.Get("EvergrandeTribute", notice.Item)
			if row == nil {
				return nil, Deny("unknown tribute item")
			}
			if err = e.evergrandeTributeAward(actor, award, row, "rev"); err != nil {
				return nil, err
			}
			if notice.Received == nil {
				notice.Received = map[int64]bool{}
			}
			notice.Received[actor.ID] = true
			p.Received[actor.ID]++
			p.Exp += row.N("rev_power")
			counts[notice.Item]++
		}
		out = map[string]any{"awardData": award, "tributeNum": counts}
	case "revTributeLvAward":
		level := e.evergrandeTributeLevel(p.Exp)
		claimed := int64(0)
		if p.Claimed[actor.ID] == nil {
			p.Claimed[actor.ID] = map[int64]bool{}
		}
		for _, row := range e.Config.Tables["EvergrandeTributeUpgrade"] {
			lv := row.N("lv")
			if lv <= 0 || lv > level || p.Claimed[actor.ID][lv] {
				continue
			}
			ids, counts := row.A("award"), row.A("award_count")
			if len(ids) == 0 || len(ids) != len(counts) {
				return nil, Deny("invalid tribute level reward")
			}
			for i, id := range ids {
				if err = e.Grant(actor, award, gameconfig.Number(id), gameconfig.Number(counts[i])); err != nil {
					return nil, err
				}
			}
			p.Claimed[actor.ID][lv] = true
			claimed++
		}
		if claimed == 0 {
			return nil, Deny("no unclaimed tribute level reward")
		}
		view := e.evergrandeTributeHome(p, actor.ID)
		view["awardData"] = award
		out = view
	default:
		return nil, Deny("evergrande tribute operation unsupported")
	}
	if err = writePrivate(world, key, p); err != nil {
		return nil, err
	}
	return out, nil
}
