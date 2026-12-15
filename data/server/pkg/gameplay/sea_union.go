package gameplay

import (
	"fmt"
	"shiguang/pkg/battle"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

const seaUnionKey = "sea:union:fleets"

type SeaUnionSlot struct {
	*SeaShip
	Members []int64 `json:"members" msgpack:"members"`
}
type SeaUnionFleet struct {
	AppointPlayerID     int64           `json:"appointPlayerId" msgpack:"appointPlayerId"`
	DepartureNotified   bool            `json:"departureNotified" msgpack:"-"`
	GoldFleet           bool            `json:"goldFleet" msgpack:"goldFleet"`
	DefensePassive      []bool          `json:"defensePassive" msgpack:"-"`
	CaptainPassive      []bool          `json:"captainPassive" msgpack:"-"`
	DefenseBonuses      map[int64]int64 `json:"defenseBonuses" msgpack:"-"`
	DefenseEnemyBonuses map[int64]int64 `json:"defenseEnemyBonuses" msgpack:"-"`
	CaptainBonuses      map[int64]int64 `json:"captainBonuses" msgpack:"-"`
	CaptainEnemyBonuses map[int64]int64 `json:"captainEnemyBonuses" msgpack:"-"`

	CaptainDefense      battle.Team `json:"captainDefense" msgpack:"-"`
	CaptainGiant        string      `json:"captainGiant" msgpack:"-"`
	CaptainPower        int64       `json:"captainPower" msgpack:"-"`
	Guard               int64       `json:"guard" msgpack:"guard"`
	FellowType          int64       `json:"fellowType" msgpack:"fellowType"`
	InvitedGuard        int64       `json:"invitedGuard" msgpack:"invitedGuard"`
	InvitedTime         int64       `json:"invitedTime" msgpack:"invitedTime"`
	FellowRewardSlotIDs []int64     `json:"fellowRewardSlotIds" msgpack:"fellowRewardSlotIds"`

	OriginalShares map[int64]*Award `json:"originalShares" msgpack:"-"`
	Defense        battle.Team      `json:"defense" msgpack:"-"`
	Giant          string           `json:"giant" msgpack:"giant"`
	ServerID       int64            `json:"serverId" msgpack:"serverId"`
	BattleNum      int64            `json:"battleNum" msgpack:"battleNum"`
	LastBattleTime int64            `json:"lastBattleTime" msgpack:"lastBattleTime"`
	Robbers        map[int64]int64  `json:"robbers" msgpack:"-"`
	Battles        []SeaBattle      `json:"battles" msgpack:"-"`
	RefreshCount   int64            `json:"refreshCount" msgpack:"-"`
	Score          int64            `json:"score" msgpack:"-"`
	StashScore     int64            `json:"stashScore" msgpack:"-"`
	Stash          []*SeaUnionSlot  `json:"stash" msgpack:"-"`
	UUID           string           `json:"uuid" msgpack:"uuid"`
	UnionID        int64            `json:"unionId" msgpack:"unionId"`
	Captain        int64            `json:"captain" msgpack:"captain"`
	PrepareTime    int64            `json:"prepareTime" msgpack:"prepareTime"`
	StartTime      int64            `json:"startTime" msgpack:"startTime"`
	EndTime        int64            `json:"endTime" msgpack:"endTime"`
	Power          int64            `json:"power" msgpack:"power"`
	List           []*SeaUnionSlot  `json:"list" msgpack:"list"`
	Donate         map[int64]int64  `json:"donations" msgpack:"-"`
	Shares         map[int64]*Award `json:"shares" msgpack:"-"`
	Claimed        map[int64]bool   `json:"claimed" msgpack:"-"`
	Pending        int64            `json:"pendingDonation" msgpack:"-"`
}

func (f *SeaUnionFleet) has(id int64) bool {
	if id == f.Captain {
		return true
	}
	for _, s := range f.List {
		for _, m := range s.Members {
			if m == id {
				return true
			}
		}
	}
	return false
}
func (f *SeaUnionFleet) view(id, now int64) map[string]any {
	claimable := int64(0)
	if f.EndTime > 0 && now >= f.EndTime && !f.Claimed[id] {
		for _, slot := range f.List {
			for _, member := range slot.Members {
				if member == id {
					claimable = slot.SlotID
				}
			}
		}
	}
	return map[string]any{"appointPlayerId": f.AppointPlayerID, "goldFleet": f.GoldFleet, "uuid": f.UUID, "unionId": f.UnionID, "captain": f.Captain, "guard": f.Guard, "fellowType": f.FellowType, "invitedGuard": f.InvitedGuard, "invitedTime": f.InvitedTime, "fellowRewardSlotIds": f.FellowRewardSlotIDs, "prepareTime": f.PrepareTime, "startTime": f.StartTime, "endTime": f.EndTime, "power": f.Power, "list": f.List, "myDonateCount": f.Donate[id], "canApply": f.Captain > 0 && !f.has(id) && f.StartTime == 0, "claimableSlotId": claimable, "stashList": f.Stash, "fleetScore": f.Score, "stashFleetScore": f.StashScore, "evolveRefreshCount": f.RefreshCount}
}

// The first foundation group owns preparation, real members and donations.
// It never invents departure, battle, cargo claim or paid golden-fleet rights.
func (e *Engine) SeaUnion(shared, unions, actor, target *storage.Role, op string, args gameconfig.Row) (any, error) {
	if op == "getGoldenShipInfo" || op == "goGoldFleet" {
		return e.SeaGold(shared, unions, actor, op)
	}
	if Get(actor, Key(2004, 6141)) == 0 {
		return nil, Deny("sea trade locked")
	}
	if out, handled, err := e.seaUnionOwnedSettlement(shared, actor, op, args); handled {
		return out, err
	}
	registry, err := ReadUnions(unions)
	if err != nil {
		return nil, err
	}
	g := registry.ForRole(actor.ID)
	if g == nil || g.Members[actor.ID].Account != actor.Account {
		return nil, Deny("sea fleet requires actual union membership")
	}
	if op != "getUnionShipInfo" && (g.Level < e.Config.Constants.N("SEA_TRADE_UNION_LEVEL") || int64(len(g.Members)) < e.Config.Constants.N("SEA_TRADE_UNION_MEM_COUNT")) {
		return nil, Deny("union fleet level or member requirement unmet")
	}
	if op != "getUnionShipInfo" && e.Sec() < g.Members[actor.ID].Joined+e.Config.Constants.N("SEA_TRADE_UNION_JOIN_CD") {
		return nil, Deny("union sea join cooldown")
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, err
	}
	if fleets == nil {
		fleets = map[int64]*SeaUnionFleet{}
	}
	f := fleets[g.ID]
	if uuid, _ := args["uuid"].(string); uuid != "" {
		if selected := seaFleetByUUID(fleets, g.ID, uuid); selected != nil {
			f = selected
		}
	}
	if f == nil {
		f = &SeaUnionFleet{UUID: fmt.Sprintf("union-%d-%d", g.ID, e.Sec()), UnionID: g.ID, List: []*SeaUnionSlot{}, Donate: map[int64]int64{}}
		fleets[g.ID] = f
	}
	if f.Donate == nil {
		f.Donate = map[int64]int64{}
	}
	if f.Captain != 0 && f.StartTime == 0 {
		if _, exists := g.Members[f.Captain]; !exists && f.StartTime == 0 {
			f.Captain = 0
		}
	}
	if op != "getUnionShipInfo" && op != "appointCaptain" && op != "getUnionTradeRecord" {
		uuid, _ := args["uuid"].(string)
		if uuid == "" || uuid != f.UUID {
			return nil, Deny("union fleet changed")
		}
	}
	if err := e.seaUnionDepart(f, g); err != nil {
		return nil, err
	}
	if op == "getUnionShipInfo" || op == "appointCaptain" {
		f, err = e.seaUnionRoll(shared, f)
		if err != nil {
			return nil, err
		}
		fleets[g.ID] = f
	}
	donate := func(n int64) error {
		if n < 0 || n > e.Config.Constants.N("SEA_TRADE_DONATE_LIMIT")-f.Donate[actor.ID] {
			return Deny("union fleet donation cap")
		}
		if err := Spend(actor, 171001, n); err != nil {
			return err
		}
		f.Donate[actor.ID] += n
		f.Pending += n
		return nil
	}
	var out any
	switch op {
	case "getGuard", "inviteGuard", "appointGuard", "acceptGuard", "refuseGuard", "cancelInviteGuard", "setFellowReward":
		var err error
		out, err = e.seaUnionGuard(shared, g, actor, target, f, op, args)
		if err != nil {
			return nil, err
		}
	case "refreshUnionShip", "stashUnionReward", "restoreUnionReward":
		if err := e.seaUnionRefresh(actor, f, op); err != nil {
			return nil, err
		}
	case "getUnionTradeRecord":
		records, err := readPrivate[[]map[string]any](actor, "sea:union:records")
		if err != nil {
			return nil, err
		}
		if records == nil {
			records = []map[string]any{}
		}
		out = map[string]any{"unionList": records}
	case "getUnionReward":
		var err error
		out, err = e.seaUnionClaim(actor, f, args.N("slotId"))
		if err != nil {
			return nil, err
		}
	case "getUnionShipInfo":
	case "appointCaptain":
		if g.Leader != actor.ID {
			return nil, Deny("only union leader appoints captain")
		}
		if target == nil || target.ID != args.N("targetPlayerId") || g.Members[target.ID].Account != target.Account || Get(target, 1061) != Get(actor, 1061) {
			return nil, Deny("captain is not an actual same-server member")
		}
		if f.Captain > 0 {
			if f.Captain == target.ID {
				return f.view(actor.ID, e.Sec()*1000), nil
			}
			return nil, Deny("captain already assigned")
		}
		if Get(target, Key(2004, 6141)) == 0 || e.Sec() < g.Members[target.ID].Joined+e.Config.Constants.N("SEA_TRADE_UNION_JOIN_CD") {
			return nil, Deny("captain sea qualification unavailable")
		}
		if err := e.seaUnionSnapshot(f, target); err != nil {
			return nil, err
		}
		f.AppointPlayerID = actor.ID
		if len(f.List) > 0 {
			for _, slot := range f.List {
				kept := []int64{}
				for _, id := range slot.Members {
					if id != target.ID {
						kept = append(kept, id)
					}
				}
				slot.Members = kept
			}
			f.List[0].Members = []int64{target.ID}
			seaUnionFellowMembers(f)
			f.Captain = target.ID
			if f.Guard == 0 || f.FellowType == 1 {
				f.Power = Get(target, 8099)
			}
			f.PrepareTime = e.Sec() * 1000
			break
		}
		// Local initial fleet: original type1 captain manifest plus type2 escorts.
		list := []*SeaUnionSlot{}
		for slot := int64(1); slot <= 1+e.Config.Constants.N("SEA_TRADE_SUB_SHIP_NUM"); slot++ {
			kind := int64(2)
			if slot == 1 {
				kind = 1
			}
			var row gameconfig.Row
			for _, candidate := range e.Config.Tables["SeaTradeShipReward"] {
				if candidate.N("ship") == 7 && candidate.N("type") == kind {
					row = candidate
					break
				}
			}
			if row == nil {
				return nil, Deny("union fleet cargo configuration unavailable")
			}
			ship, err := e.seaShipFromReward(target, slot, row)
			if err != nil {
				return nil, err
			}
			members := []int64{}
			if slot == 1 {
				members = append(members, target.ID)
			}
			list = append(list, &SeaUnionSlot{SeaShip: ship, Members: members})
		}
		f.Captain = target.ID
		f.PrepareTime = e.Sec() * 1000
		if f.Guard == 0 || f.FellowType == 1 {
			f.Power = Get(target, 8099)
		}
		f.List = list
	case "apply":
		if f.Captain == 0 || f.StartTime > 0 {
			return nil, Deny("union fleet registration closed")
		}
		slot := args.N("slotId")
		if slot < 2 || slot > int64(len(f.List)) || f.has(actor.ID) {
			return nil, Deny("invalid or duplicate union passenger")
		}
		if int64(len(f.List[slot-1].Members)) >= e.Config.Constants.N("SEA_TRADE_SUB_SHIP_MEMBER_COUNT") {
			return nil, Deny("union ship full")
		}
		if err := donate(args.N("donateCount")); err != nil {
			return nil, err
		}
		f.List[slot-1].Members = append(f.List[slot-1].Members, actor.ID)
	case "donate":
		if f.Captain == 0 || actor.ID == f.Captain || !f.has(actor.ID) || f.StartTime > 0 || args.N("itemId") != 171001 || args.N("count") <= 0 {
			return nil, Deny("invalid union fleet donation")
		}
		if err := donate(args.N("count")); err != nil {
			return nil, err
		}
	case "getDonation":
		if f.Captain != actor.ID {
			return nil, Deny("only captain collects donations")
		}
		award := NewAward()
		if f.Pending > 0 {
			if err := e.Grant(actor, award, 171001, f.Pending); err != nil {
				return nil, err
			}
			f.Pending = 0
		}
		out = map[string]any{"awardData": award}
	default:
		return nil, Deny("unsupported union sea operation")
	}
	if err = writePrivate(shared, seaUnionKey, fleets); err != nil {
		return nil, err
	}
	if out != nil {
		return out, nil
	}
	if op == "getUnionShipInfo" {
		old, err := seaUnionOutstanding(shared, actor.ID)
		if err != nil {
			return nil, err
		}
		if old != nil {
			view := old.view(actor.ID, e.Sec()*1000)
			view["joined"] = true // Existing cargo must remain accessible for settlement.
			return view, nil
		}
		view := f.view(actor.ID, e.Sec()*1000)
		if f.Captain == 0 && len(f.List) == 0 {
			// Native TradeMainCell only builds the appointment button for a slot.
			// These are display-only empty berths, not persisted cargo or members.
			berths := []*SeaUnionSlot{}
			for slot := int64(1); slot <= 1+e.Config.Constants.N("SEA_TRADE_SUB_SHIP_NUM"); slot++ {
				berths = append(berths, &SeaUnionSlot{SeaShip: &SeaShip{SlotID: slot, ShipID: 7, AwardData: NewAward()}, Members: []int64{}})
			}
			view["list"] = berths
		}
		view["joined"] = g.Level >= e.Config.Constants.N("SEA_TRADE_UNION_LEVEL") && int64(len(g.Members)) >= e.Config.Constants.N("SEA_TRADE_UNION_MEM_COUNT") && e.Sec() >= g.Members[actor.ID].Joined+e.Config.Constants.N("SEA_TRADE_UNION_JOIN_CD")
		return view, nil
	}
	return f.view(actor.ID, e.Sec()*1000), nil
}
