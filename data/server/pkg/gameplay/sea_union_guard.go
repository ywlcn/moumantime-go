package gameplay

import (
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
	"strings"
)

const seaUnionGuardTimesKey = "sea:union:guard-times"

func (f *SeaUnionFleet) defenderID() int64 {
	if f.Guard > 0 && f.FellowType == 0 {
		return f.Guard
	}
	return f.Captain
}
func seaUnionMergeShare(shares map[int64]*Award, id int64, a *Award) {
	old := shares[id]
	if old == nil {
		shares[id] = a
		return
	}
	for i, key := range a.IDs {
		found := false
		for j, k := range old.IDs {
			if key == k {
				old.Counts[j] += a.Counts[i]
				found = true
				break
			}
		}
		if !found {
			old.IDs = append(old.IDs, key)
			old.Counts = append(old.Counts, a.Counts[i])
		}
	}
}
func seaUnionRemoveMember(f *SeaUnionFleet, id int64) {
	for _, slot := range f.List {
		kept := []int64{}
		for _, member := range slot.Members {
			if member != id {
				kept = append(kept, member)
			}
		}
		slot.Members = kept
	}
}
func seaUnionFellowMembers(f *SeaUnionFleet) {
	if f.Guard == 0 {
		return
	}
	seaUnionRemoveMember(f, f.Guard)
	for _, slot := range f.List {
		chosen := slot.SlotID == 1
		for _, id := range f.FellowRewardSlotIDs {
			if slot.SlotID == id {
				chosen = true
			}
		}
		if chosen {
			slot.Members = append(slot.Members, f.Guard)
		}
	}
}
func (e *Engine) seaUnionGuardMaintenance(f *SeaUnionFleet, g *UnionData) {
	if f.StartTime > 0 {
		return
	}
	if f.InvitedGuard > 0 && (e.Sec()*1000 >= f.InvitedTime+e.Config.Constants.N("SEA_TRADE_INVITE_FORMATION_TIME")*1000 || g.Members[f.InvitedGuard].ID == 0) {
		f.InvitedGuard = 0
		f.InvitedTime = 0
	}
	if f.Guard > 0 && g.Members[f.Guard].ID == 0 {
		seaUnionRemoveMember(f, f.Guard)
		f.Guard = 0
		f.Defense = f.CaptainDefense
		f.DefensePassive = f.CaptainPassive
		f.DefenseBonuses, f.DefenseEnemyBonuses = f.CaptainBonuses, f.CaptainEnemyBonuses
		f.Giant = f.CaptainGiant
		f.Power = f.CaptainPower
	}
}
func (e *Engine) seaUnionGuard(shared *storage.Role, g *UnionData, actor, target *storage.Role, f *SeaUnionFleet, op string, args gameconfig.Row) (any, error) {
	times, err := readPrivate[map[int64]int64](shared, seaUnionGuardTimesKey)
	if err != nil {
		return nil, err
	}
	if times == nil {
		times = map[int64]int64{}
	}
	if op == "getGuard" {
		ids := []int64{}
		for id := range times {
			if _, ok := g.Members[id]; ok {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		values := []int64{}
		for _, id := range ids {
			values = append(values, times[id])
		}
		return map[string]any{"playerList": ids, "guardTime": values}, nil
	}
	if f.StartTime > 0 || f.Captain == 0 {
		return nil, Deny("fellow changes require preparing fleet")
	}
	switch op {
	case "setFellowReward":
		// The native client opens cargo selection for the accepted fellow.
		// Keep captain preparation compatible until a fellow has accepted.
		if (f.Guard > 0 && actor.ID != f.Guard) || (f.Guard == 0 && actor.ID != f.Captain) {
			return nil, Deny("only the current fellow selects fellow cargo")
		}
		ids, ok := args["slotIds"].([]int64)
		if !ok || int64(len(ids)) != e.Config.Constants.N("SEA_TRADE_FELLOW_SHIP_NUM") {
			return nil, Deny("select configured fellow cargo count")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if id < 2 || id > int64(len(f.List)) || seen[id] {
				return nil, Deny("invalid fellow cargo slot")
			}
			seen[id] = true
		}
		f.FellowRewardSlotIDs = append([]int64{}, ids...)
		sort.Slice(f.FellowRewardSlotIDs, func(i, j int) bool { return f.FellowRewardSlotIDs[i] < f.FellowRewardSlotIDs[j] })
		seaUnionFellowMembers(f)
	case "inviteGuard", "appointGuard":
		if actor.ID != f.Captain || f.Guard > 0 || f.InvitedGuard > 0 {
			return nil, Deny("captain invitation unavailable")
		}
		kind := args.N("fellowType")
		if kind < 0 || kind > 1 {
			return nil, Deny("unknown fellow type")
		}
		if target == nil || target.ID != args.N("targetPlayerId") || target.ID == f.Captain || g.Members[target.ID].Account != target.Account || Get(target, 1061) != f.ServerID || Get(target, Key(2004, 6141)) == 0 || e.Sec() < g.Members[target.ID].Joined+e.Config.Constants.N("SEA_TRADE_UNION_JOIN_CD") {
			return nil, Deny("fellow is not an actual eligible member")
		}
		if times[target.ID] > 0 && e.Sec()*1000 < times[target.ID]+e.Config.Constants.N("SEA_TRADE_GUARD_CD")*1000 {
			return nil, Deny("fellow serving cooldown")
		}
		f.InvitedGuard = target.ID
		f.InvitedTime = e.Sec() * 1000
		f.FellowType = kind
	case "acceptGuard":
		if actor.ID != f.InvitedGuard || f.Guard > 0 {
			return nil, Deny("no invitation for this player")
		}
		if times[actor.ID] > 0 && e.Sec()*1000 < times[actor.ID]+e.Config.Constants.N("SEA_TRADE_GUARD_CD")*1000 {
			return nil, Deny("fellow serving cooldown")
		}
		if f.FellowType == 0 {
			if len(f.CaptainDefense.Giants) == 0 {
				f.CaptainDefense, f.CaptainGiant, f.CaptainPower = f.Defense, f.Giant, f.Power
				f.CaptainPassive = f.DefensePassive
				f.CaptainBonuses, f.CaptainEnemyBonuses = f.DefenseBonuses, f.DefenseEnemyBonuses
			}
			if len(e.Config.Tables["ClimbRank"]) == 0 {
				return nil, Deny("combat config unavailable")
			}
			own, _, err := e.configuredGiantListTeams(actor, e.Config.Tables["ClimbRank"][0])
			if err != nil {
				return nil, err
			}
			ids := []string{}
			for _, giant := range own.Giants {
				ids = append(ids, fmt.Sprint(giant.Tid))
			}
			f.Defense = own
			f.DefensePassive = seaUnionPassiveFlags(own)
			f.DefenseBonuses, f.DefenseEnemyBonuses = own.Bonuses, own.EnemyBonuses
			f.Giant = strings.Join(ids, ";")
			f.Power = Get(actor, 8099)
		}
		f.Guard = actor.ID
		f.InvitedGuard = 0
		f.InvitedTime = 0
		times[actor.ID] = e.Sec() * 1000
		seaUnionFellowMembers(f)
		if err = writePrivate(shared, seaUnionGuardTimesKey, times); err != nil {
			return nil, err
		}
	case "refuseGuard":
		if actor.ID != f.InvitedGuard {
			return nil, Deny("no invitation for this player")
		}
		f.InvitedGuard = 0
		f.InvitedTime = 0
	case "cancelInviteGuard":
		if actor.ID != f.Captain || f.InvitedGuard == 0 {
			return nil, Deny("no captain invitation to cancel")
		}
		f.InvitedGuard = 0
		f.InvitedTime = 0
	default:
		return nil, Deny("unsupported fellow action")
	}
	return nil, nil
}

type SeaUnionGuardNotice struct {
	Account string
	OpCode  int
	Data    any
}

// Notifications are emitted only after commit; login reconstructs these states.
func (e *Engine) SeaUnionGuardNotices(shared, unions, actor *storage.Role, op string, args gameconfig.Row) []SeaUnionGuardNotice {
	switch op {
	case "inviteGuard", "appointGuard", "acceptGuard", "refuseGuard", "cancelInviteGuard", "setFellowReward":
	default:
		return nil
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil
	}
	g := registry.ForRole(actor.ID)
	if g == nil {
		return nil
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil
	}
	uuid, _ := args["uuid"].(string)
	f := seaFleetByUUID(fleets, g.ID, uuid)
	if f == nil {
		return nil
	}
	out := []SeaUnionGuardNotice{}
	for id, member := range g.Members {
		if member.Account != "" {
			out = append(out, SeaUnionGuardNotice{member.Account, 200706, map[string]any{"shipRsp": f.view(id, e.Sec()*1000)}})
		}
	}
	if op == "inviteGuard" || op == "appointGuard" {
		out = append(out, SeaUnionGuardNotice{g.Members[f.InvitedGuard].Account, 200700, map[string]any{"uuid": f.UUID, "time": f.InvitedTime, "fellowType": f.FellowType, "goldFleet": f.GoldFleet}})
	}
	if op == "acceptGuard" {
		out = append(out, SeaUnionGuardNotice{g.Members[f.Captain].Account, 200705, map[string]any{"uuid": f.UUID, "fellowId": actor.ID}})
	}
	if op == "cancelInviteGuard" || op == "refuseGuard" {
		for _, member := range g.Members {
			if member.Account != "" {
				out = append(out, SeaUnionGuardNotice{member.Account, 200708, map[string]any{"uuid": f.UUID}})
			}
		}
	}
	return out
}
