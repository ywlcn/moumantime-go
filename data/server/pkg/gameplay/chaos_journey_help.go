package gameplay

import (
	"fmt"
	"math"
	"shiguang/pkg/storage"
	"sort"
	"strconv"
)

const chaosHelpKey = "chaos-journey:help:v1"

type ChaosHelpRecord struct {
	Owner, Union, Created, Discovered, Event, Region, HP, Maximum int64
	Account                                                       string
	Claimed                                                       bool
	Helpers                                                       map[int64]string
}
type ChaosHelpBook struct {
	Period, Serial int64
	Records        map[int64]*ChaosHelpRecord
	HelpCounts     map[int64]int64
}

func (e *Engine) chaosHelpBook(world *storage.Role) (*ChaosHelpBook, error) {
	p, _, _ := e.activityPeriod()
	b, err := readPrivate[*ChaosHelpBook](world, chaosHelpKey)
	if err != nil {
		return nil, err
	}
	if b == nil || b.Period != p {
		b = &ChaosHelpBook{Period: p, Records: map[int64]*ChaosHelpRecord{}, HelpCounts: map[int64]int64{}}
	}
	if b.Records == nil {
		b.Records = map[int64]*ChaosHelpRecord{}
	}
	if b.HelpCounts == nil {
		b.HelpCounts = map[int64]int64{}
	}
	if len(b.Records) > 4096 {
		return nil, fmt.Errorf("chaos help capacity invalid")
	}
	return b, nil
}
func (e *Engine) chaosHelpMember(world, actor *storage.Role) (int64, error) {
	if Get(actor, Key(2004, 8022)) == 0 {
		return 0, Deny("chaos help locked")
	}
	u, err := ReadUnions(world)
	if err != nil {
		return 0, err
	}
	id := Get(actor, 1052)
	g := u.Guilds[id]
	if id <= 0 || g == nil || g.Members[actor.ID].Account != actor.Account {
		return 0, Deny("chaos help current member required")
	}
	return id, nil
}
func (e *Engine) ChaosHelpOwner(world, actor *storage.Role, owner, created int64) (string, error) {
	id, err := e.chaosHelpMember(world, actor)
	if err != nil {
		return "", err
	}
	b, err := e.chaosHelpBook(world)
	if err != nil {
		return "", err
	}
	r := b.Records[owner]
	if r == nil || r.Created != created || r.Union != id || r.Account == "" || r.Claimed {
		return "", Deny("chaos help unavailable")
	}
	return r.Account, nil
}
func (e *Engine) chaosHelp(world, actor, owner *storage.Role, op string, activity, action, created int64) (any, error) {
	if activity != 818 {
		return nil, Deny("invalid chaos help activity")
	}
	if op == "eventAction" && action == 2 {
		p, _, _ := e.activityPeriod()
		s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
		if err != nil {
			return nil, err
		}
		if Get(actor, Key(2004, 8022)) == 0 || s == nil || s.Period != p || !s.Entered || s.Event == nil || (s.Event.ID != 100+s.Region && s.Event.TargetPlayerID == 0) {
			return nil, Deny("actual PVE event required")
		}
		s.Event = nil
		s.PVPAccount = ""
		if err = writePrivate(actor, chaosJourneyStateKey, s); err != nil {
			return nil, err
		}
		return e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
	}
	id, err := e.chaosHelpMember(world, actor)
	if err != nil {
		return nil, err
	}
	b, err := e.chaosHelpBook(world)
	if err != nil {
		return nil, err
	}
	if op == "helpList" {
		rows := []any{}
		unions, err := ReadUnions(world)
		if err != nil {
			return nil, err
		}
		for _, r := range b.Records {
			if r == nil || r.Union != id || r.Claimed || unions.Guilds[id].Members[r.Owner].Account != r.Account {
				continue
			}
			if r.HP < 0 || r.HP > r.Maximum {
				return nil, fmt.Errorf("invalid help HP")
			}
			a := NewAward()
			a.IDs = append(a.IDs, Key(13005, 101000))
			a.Counts = append(a.Counts, 1)
			rows = append(rows, map[string]any{"ownerId": r.Owner, "eventId": r.Event, "createTime": r.Created, "discoverTime": r.Discovered, "curHp": fmt.Sprint(r.HP), "maxHp": fmt.Sprint(r.Maximum), "done": r.HP == 0, "assisted": r.Helpers[actor.ID] == actor.Account, "awardData": a})
		}
		sort.Slice(rows, func(i, j int) bool {
			return rows[i].(map[string]any)["createTime"].(int64) < rows[j].(map[string]any)["createTime"].(int64)
		})
		return map[string]any{"helpList": rows, "helpNum": b.HelpCounts[actor.ID]}, nil
	}
	p, _, _ := e.activityPeriod()
	s, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	if s == nil || s.Period != p || !s.Entered {
		return nil, Deny("enter chaos before help")
	}
	switch op {
	case "eventAction":
		if s.Event == nil || s.Event.ID != 100+s.Region {
			return nil, Deny("actual PVE event required")
		}
		if action != 1 {
			return nil, Deny("invalid chaos event action")
		}
		old := b.Records[actor.ID]
		if old != nil && old.Discovered == s.Event.Discovered && !old.Claimed {
			return nil, Deny("already requested help")
		}
		if old != nil && old.HP == 0 && !old.Claimed {
			return nil, Deny("claim completed help first")
		}
		if old == nil && len(b.Records) >= 4096 {
			return nil, Deny("chaos help capacity reached")
		}
		hp, er := strconv.ParseInt(s.Event.CurHP, 10, 64)
		if er != nil {
			return nil, er
		}
		maximum, er := strconv.ParseInt(s.Event.MaxHP, 10, 64)
		if er != nil || hp <= 0 || maximum < hp {
			return nil, fmt.Errorf("invalid PVE help health")
		}
		if b.Serial < 0 || b.Serial == math.MaxInt64 {
			return nil, fmt.Errorf("chaos help identity overflow")
		}
		b.Serial = max(b.Serial+1, e.Sec()*1000)
		b.Records[actor.ID] = &ChaosHelpRecord{Owner: actor.ID, Union: id, Created: b.Serial, Discovered: s.Event.Discovered, Event: s.Event.ID, Region: s.Region, HP: hp, Maximum: maximum, Account: actor.Account, Helpers: map[int64]string{}}
	case "helpAssist":
		if owner == nil || owner.ID == actor.ID {
			return nil, Deny("cannot assist self")
		}
		r := b.Records[owner.ID]
		if r != nil && (r.Owner != owner.ID || r.HP < 0 || r.Maximum <= 0 || r.HP > r.Maximum) {
			return nil, fmt.Errorf("invalid persisted help target")
		}
		if r == nil || r.Created != created || r.Union != id || r.Account != owner.Account || r.Claimed || r.HP <= 0 {
			return nil, Deny("chaos help unavailable")
		}
		ownGuild, er := e.chaosHelpMember(world, owner)
		if er != nil {
			return nil, er
		}
		if ownGuild != id {
			return nil, Deny("help owner changed guild")
		}
		if r.Helpers[actor.ID] != "" {
			return nil, Deny("already assisted")
		}
		if len(r.Helpers) >= 512 {
			return nil, Deny("help member limit")
		}
		power, er := e.chaosPVEPower(actor)
		if er != nil {
			return nil, er
		}
		hit := min(power, r.HP)
		r.HP -= hit
		if r.HP == 0 {
			if er = e.chaosRumorAppend(world, actor.ID, owner.ID, r.Event, 0, 0); er != nil {
				return nil, er
			}
		}
		if r.Helpers == nil {
			r.Helpers = map[int64]string{}
		}
		r.Helpers[actor.ID] = actor.Account
		if b.HelpCounts[actor.ID] < 0 || b.HelpCounts[actor.ID] == math.MaxInt64 {
			return nil, fmt.Errorf("chaos help count overflow")
		}
		b.HelpCounts[actor.ID]++
		os, er := readPrivate[*ChaosJourneyExploreState](owner, chaosJourneyStateKey)
		if er != nil {
			return nil, er
		}
		if os != nil && os.Period == p && os.Event != nil && os.Event.Discovered == r.Discovered {
			os.Event.CurHP = fmt.Sprint(r.HP)
			if r.HP == 0 {
				os.Event = nil
			}
			if er = writePrivate(owner, chaosJourneyStateKey, os); er != nil {
				return nil, er
			}
		}
		if err = writePrivate(world, chaosHelpKey, b); err != nil {
			return nil, err
		}
		out, er := e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
		if er != nil {
			return nil, er
		}
		out.(map[string]any)["damage"] = fmt.Sprint(hit)
		return out, nil
	case "helpClaim":
		r := b.Records[actor.ID]
		if r != nil && (r.Owner != actor.ID || r.HP < 0 || r.Maximum <= 0 || r.HP > r.Maximum) {
			return nil, fmt.Errorf("invalid persisted help target")
		}
		if r == nil || r.Created != created || r.Account != actor.Account || r.Union != id || r.HP != 0 || r.Claimed {
			return nil, Deny("completed help reward unavailable")
		}
		award := NewAward()
		if err = e.Grant(actor, award, 101000, 1); err != nil {
			return nil, err
		}
		if s.Score < 0 || s.Score == math.MaxInt64 {
			return nil, fmt.Errorf("chaos help score overflow")
		}
		s.Score++
		s.Logs = append(s.Logs, ChaosJourneyExploreLog{Created: e.Sec() * 1000, Event: r.Event, Type: 1, Award: "101000=1", BuffID: 101000, BuffNum: 1})
		if len(s.Logs) > 100 {
			s.Logs = s.Logs[len(s.Logs)-100:]
		}
		r.Claimed = true
		if err = writePrivate(actor, chaosJourneyStateKey, s); err != nil {
			return nil, err
		}
		if err = writePrivate(world, chaosHelpKey, b); err != nil {
			return nil, err
		}
		return map[string]any{"awardData": award}, nil
	default:
		return nil, Deny("unknown chaos help operation")
	}
	if err = writePrivate(world, chaosHelpKey, b); err != nil {
		return nil, err
	}
	return e.ChaosJourneyExplore(actor, "enter", 818, 0, 0, 0)
}

// Serializes the owner's direct battle with assists and closes the help receipt
// when the owner already earned the direct battle reward.
func (e *Engine) chaosExploreWithHelp(world, actor *storage.Role, op string, activity, count, wonder, energy int64) (any, error) {
	before, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	discover := int64(0)
	if before != nil && before.Event != nil {
		discover = before.Event.Discovered
	}
	out, err := e.ChaosJourneyExplore(actor, op, activity, count, wonder, energy)
	if err != nil {
		return nil, err
	}
	if op == "executeEvent" && before != nil && before.Event != nil && before.Event.ID >= 101 {
		if win, ok := out.(map[string]any)["win"].(bool); ok && win {
			if er := e.chaosRumorAppend(world, actor.ID, 0, before.Event.ID, 101000, 1); er != nil {
				return nil, er
			}
		}
	}
	if op != "executeEvent" || discover == 0 {
		return out, nil
	}
	b, err := e.chaosHelpBook(world)
	if err != nil {
		return nil, err
	}
	r := b.Records[actor.ID]
	if r == nil || r.Discovered != discover || r.Claimed {
		return out, nil
	}
	after, err := readPrivate[*ChaosJourneyExploreState](actor, chaosJourneyStateKey)
	if err != nil {
		return nil, err
	}
	if after.Event == nil {
		r.HP = 0
		r.Claimed = true
	} else {
		r.HP, err = strconv.ParseInt(after.Event.CurHP, 10, 64)
		if err != nil {
			return nil, err
		}
	}
	if err = writePrivate(world, chaosHelpKey, b); err != nil {
		return nil, err
	}
	return out, nil
}
