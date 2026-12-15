package gameplay

import (
	"errors"
	"fmt"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"sort"
)

// These operating values are local compatibility choices. The recovered client
// defines their shape and use, but cfg556 contains no live event128 parameter set.
const PetFightActivityID int64 = 809

var PetFightRoomMax = int(specialPetValues("room_pet_max")[0])
var PetFightJoinMax = int(specialPetValues("join_max")[0])
var petFightFree = specialPetValues("free_count")[0]

var petFightPaid = specialPetValues("join_cost")
var ErrPetFightParticipants = errors.New("pet fight participants changed")

// Preflight participant discovery is rechecked after acquiring the world lock.
// Locking the active room peers lets the handler publish their refresh flags
// atomically with entry/settlement, without a process-local room mutex.
func (e *Engine) PetFightParticipants(shared, actor *storage.Role) ([]string, error) {
	l, err := readPrivate[PetFightLedger](shared, "petFight:rooms")
	if err != nil {
		return nil, err
	}
	accounts := map[string]bool{}
	include := func(room *PetFightRoom) {
		if room != nil {
			for _, p := range room.Pets {
				accounts[p.Account] = true
			}
			for _, receipt := range l.Receipts {
				if receipt.Current == room.ID {
					accounts[receipt.Account] = true
				}
			}
		}
	}
	if receipt := l.Receipts[actor.ID]; receipt != nil {
		include(l.Rooms[receipt.Current])
		if receipt.Settled > Get(actor, 4115) {
			include(l.Rooms[receipt.Settled])
		}
	}
	var candidate *PetFightRoom
	for _, room := range l.Rooms {
		if !room.Complete && room.Server == Get(actor, 1061) && room.End > e.Sec() && len(room.Pets) < PetFightRoomMax && petFightWaiters(&l, room.ID) < 32 && (candidate == nil || room.ID < candidate.ID) {
			candidate = room
		}
	}
	include(candidate)
	list := []string{}
	for account := range accounts {
		if account != "" {
			list = append(list, account)
		}
	}
	sort.Strings(list)
	return list, nil
}

func petFightWaiters(l *PetFightLedger, id int64) int {
	count := 0
	for _, receipt := range l.Receipts {
		if receipt.Current == id {
			count++
		}
	}
	return count
}

type PetFightPet struct {
	PetTid  int64  `json:"petTid"`
	OwnerID int64  `json:"ownerId"`
	Index   int64  `json:"index"`
	Star    int64  `json:"star"`
	Account string `json:"account"`
	Paid    int64  `json:"paid"`
	Day     int64  `json:"day"`
	HP      int64  `json:"hp"`
}
type PetFightRecord struct {
	LoseIndex  int64 `json:"loseIndex"`
	WinIndex   int64 `json:"winIndex"`
	Round      int64 `json:"round"`
	LoseInitHP int64 `json:"loseInitHp"`
	WinInitHP  int64 `json:"winInitHp"`
	WinLeftHP  int64 `json:"winLeftHp"`
}
type PetFightRoom struct {
	ID       int64            `json:"id"`
	Server   int64            `json:"server"`
	End      int64            `json:"end"`
	Pets     []PetFightPet    `json:"pets"`
	Records  []PetFightRecord `json:"records"`
	Complete bool             `json:"complete"`
	Refunded bool             `json:"refunded"`
}
type PetFightReceipt struct {
	Account string        `json:"account"`
	Current int64         `json:"current"`
	Settled int64         `json:"settled"`
	Score   int64         `json:"score"`
	History []int64       `json:"history"`
	Refunds []PetFightPet `json:"refunds"`
}
type PetFightLedger struct {
	Period   int64                      `json:"period"`
	Sequence int64                      `json:"sequence"`
	Rooms    map[int64]*PetFightRoom    `json:"rooms"`
	Receipts map[int64]*PetFightReceipt `json:"receipts"`
}

func PetFightRoomPublic(room *PetFightRoom) any {
	if room == nil {
		return nil
	}
	pets := []any{}
	roles := []int64{}
	seen := map[int64]bool{}
	for _, p := range room.Pets {
		pets = append(pets, map[string]any{"petTid": p.PetTid, "ownerId": p.OwnerID, "index": p.Index, "star": p.Star})
		if !seen[p.OwnerID] {
			seen[p.OwnerID] = true
			roles = append(roles, p.OwnerID)
		}
	}
	records := []any{}
	for _, r := range room.Records {
		records = append(records, map[string]any{"loseIndex": r.LoseIndex, "winIndex": r.WinIndex, "round": r.Round, "loseInitHp": r.LoseInitHP, "winInitHp": r.WinInitHP, "winLeftHp": r.WinLeftHP})
	}
	return map[string]any{"id": room.ID, "info": map[string]any{"petList": pets, "roleIdList": roles, "recordList": records, "endTime": room.End}}
}

func (l *PetFightLedger) receipt(r *storage.Role) *PetFightReceipt {
	if l.Receipts[r.ID] == nil {
		l.Receipts[r.ID] = &PetFightReceipt{Account: r.Account, History: []int64{}, Refunds: []PetFightPet{}}
	}
	return l.Receipts[r.ID]
}
func (e *Engine) petFightHP(id, star int64) (int64, error) {
	p := e.Config.Get("Pet", id)
	if p == nil || star < 0 || star > 1000 {
		return 0, Deny("invalid pet fight contestant")
	}
	// Same formula as client getPetHp; local initHp=quality*100, hpRate=100.
	for _, raw := range specialActivities.PetQuality {
		q := gameconfig.Row(raw)
		if q.N("quality") == p.N("quality") {
			return q.N("initHp") * (1000 + q.N("hpRate")*star) / 1000, nil
		}
	}
	return 0, Deny("pet fight quality not configured")
}

func (e *Engine) petFightSettle(l *PetFightLedger, room *PetFightRoom) error {
	if room.Complete {
		return nil
	}
	if e.Sec() < room.End && len(room.Pets) < PetFightRoomMax {
		return nil
	}
	room.End = min(room.End, e.Sec()-1)
	room.Complete = true
	if len(room.Pets) < 2 {
		room.Refunded = true
		for _, p := range room.Pets {
			receipt := l.Receipts[p.OwnerID]
			receipt.Refunds = append(receipt.Refunds, p)
			receipt.Current = 0
		}
		return nil
	}
	active := append([]PetFightPet(nil), room.Pets...)
	round := int64(1)
	// Bounded elimination: HP from the client formula decides each local duel;
	// ties use stable index, then surviving HP carries to the next round.
	for len(active) > 1 {
		next := []PetFightPet{}
		for i := 0; i < len(active); i += 2 {
			if i+1 == len(active) {
				next = append(next, active[i])
				continue
			}
			a, b := active[i], active[i+1]
			if b.HP > a.HP || b.HP == a.HP && b.Index < a.Index {
				a, b = b, a
			}
			left := max(int64(1), a.HP-b.HP/2)
			room.Records = append(room.Records, PetFightRecord{LoseIndex: b.Index, WinIndex: a.Index, Round: round, LoseInitHP: b.HP, WinInitHP: a.HP, WinLeftHP: left})
			l.Receipts[b.OwnerID].Score += specialPetScore(round)
			a.HP = left
			next = append(next, a)
		}
		active = next
		round++
	}
	l.Receipts[active[0].OwnerID].Score += specialPetScore(round)
	seen := map[int64]bool{}
	for _, p := range room.Pets {
		if seen[p.OwnerID] {
			continue
		}
		seen[p.OwnerID] = true
		receipt := l.Receipts[p.OwnerID]
		receipt.Current = 0
		receipt.Settled = room.ID
		receipt.History = append(receipt.History, room.ID)
		if len(receipt.History) > 20 {
			receipt.History = receipt.History[len(receipt.History)-20:]
		}
	}
	return nil
}

func (e *Engine) petFightProject(r *storage.Role, l *PetFightLedger, p *PetFightReceipt) (*Award, []any, error) {
	e.PetFightDaily(r)
	day := (e.Sec() + 28800) / 86400
	if r.State == nil {
		r.State = map[string]int64{}
	}
	if r.State["petFight:day"] != day {
		for _, pet := range e.Config.Tables["Pet"] {
			r.Set(Key(2115, pet.N("tid")), 0)
		}
		r.State["petFight:day"] = day
	}
	a := NewAward()
	joins := []any{}
	for _, v := range p.Refunds {
		if v.Paid > 0 {
			if err := e.Grant(r, a, e.Config.Constants.N("PET_FIGHT_JOIN_ITEM"), v.Paid); err != nil {
				return nil, nil, err
			}
		}
		if v.Day == day {
			r.Set(Key(2115, v.PetTid), max(int64(0), Get(r, Key(2115, v.PetTid))-1))
		}
		r.Set(1115, max(int64(0), Get(r, 1115)-1))
		joins = append(joins, map[string]any{"petTid": v.PetTid, "ownerId": v.OwnerID, "index": v.Index, "star": v.Star})
	}
	p.Refunds = []PetFightPet{}
	r.Set(3115, p.Score)
	r.Set(5115, p.Settled)
	r.Set(6115, p.Current)
	for _, id := range p.History {
		r.Set(Key(7115, id), true)
	}
	clearPetFightHistory(r, p.History)
	return a, joins, nil
}

// PetFightCommand runs with the world record AND actor in TransactionMany.
// World receipts hold other participants' pending scores/refunds until their
// next command, so a crash cannot lose cross-role results or grant twice.
func (e *Engine) PetFightCommand(shared, actor *storage.Role, activity int64, op string, pet int64) (any, error) {
	beforeCurrent, beforeSettled, beforeScore := Get(actor, 6115), Get(actor, 5115), Get(actor, 3115)
	if activity != PetFightActivityID || Get(actor, Key(2004, 975)) == 0 {
		return nil, Deny("pet fight activity unavailable")
	}
	l, err := readPrivate[PetFightLedger](shared, "petFight:rooms")
	if err != nil {
		return nil, err
	}
	start, end, showEnd := e.activityPeriod()
	if e.Sec() >= showEnd {
		return nil, Deny("pet fight activity ended")
	}
	if l.Period != start {
		// Finish prior-period rooms before a reset so paid entries remain refundable.
		// Requests after a weekly boundary cannot silently discard pending assets.
		for _, room := range l.Rooms {
			if !room.Complete {
				room.End = e.Sec() - 1
				if err = e.petFightSettle(&l, room); err != nil {
					return nil, err
				}
			}
		}
		l.Period = start
		for _, p := range l.Receipts {
			p.Score = 0
			p.Current = 0
			p.Settled = 0
			p.History = []int64{}
		}
	}
	if l.Rooms == nil {
		l.Rooms = map[int64]*PetFightRoom{}
	}
	if l.Receipts == nil {
		l.Receipts = map[int64]*PetFightReceipt{}
	}
	if len(l.Receipts) >= 2048 && l.Receipts[actor.ID] == nil {
		return nil, Deny("pet fight participant capacity")
	}
	p := l.receipt(actor)
	if p.Account != actor.Account {
		return nil, Deny("pet fight role ownership mismatch")
	}
	for _, room := range l.Rooms {
		if err = e.petFightSettle(&l, room); err != nil {
			return nil, err
		}
	}
	award, returned, err := e.petFightProject(actor, &l, p)
	if err != nil {
		return nil, err
	}
	// Retain referenced history and unsettled rooms; prune only unreferenced,
	// completed rooms so no participant loses their report before reading it.
	keep := map[int64]bool{}
	for _, p := range l.Receipts {
		for _, id := range p.History {
			keep[id] = true
		}
	}
	for id, room := range l.Rooms {
		if room.Complete && !keep[id] && room.End < e.Sec()-3600 {
			delete(l.Rooms, id)
		}
	}
	var out any
	switch op {
	case "getJoinRoomList":
		list := []any{}
		for _, id := range p.History {
			if room := l.Rooms[id]; room != nil && room.Server == Get(actor, 1061) {
				list = append(list, PetFightRoomPublic(room))
			}
		}
		out = list
	case "getSettleRoom":
		room := l.Rooms[p.Settled]
		if room == nil || room.Refunded || !room.Complete {
			return nil, Deny("no settled pet fight room")
		}
		actor.Set(4115, room.ID)
		out = map[string]any{"roomInfo": PetFightRoomPublic(room)}
	case "getRoomInfo", "addPet":
		if e.Sec() >= end {
			return nil, Deny("pet fight entry closed")
		}
		if op == "addPet" && p.Settled > Get(actor, 4115) {
			return nil, Deny("read settled pet fight report before re-entry")
		}
		room := l.Rooms[p.Current]
		if room == nil || room.Complete {
			ids := []int64{}
			for id, candidate := range l.Rooms {
				if !candidate.Complete && candidate.Server == Get(actor, 1061) && len(candidate.Pets) < PetFightRoomMax && candidate.End > e.Sec() && petFightWaiters(&l, candidate.ID) < 32 {
					ids = append(ids, id)
				}
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			if len(ids) > 0 {
				room = l.Rooms[ids[0]]
			} else {
				if len(l.Rooms) >= 256 {
					return nil, Deny("pet fight rooms temporarily full")
				}
				// ID*100000+7115 must remain exactly representable by the JS client.
				l.Sequence = max(l.Sequence+1, start/86400*1000)
				if l.Sequence > 90071992547 {
					return nil, Deny("pet fight room id exhausted")
				}
				room = &PetFightRoom{ID: l.Sequence, Server: Get(actor, 1061), End: min(end, e.Sec()+specialPetValues("time")[0]), Pets: []PetFightPet{}, Records: []PetFightRecord{}}
				l.Rooms[room.ID] = room
			}
			p.Current = room.ID
		}
		if op == "addPet" {
			if e.Config.Get("Pet", pet) == nil || Get(actor, Key(1071, pet)) == 0 {
				return nil, Deny("pet fight contestant unavailable")
			}
			own := 0
			members := map[int64]bool{}
			for _, entry := range room.Pets {
				members[entry.OwnerID] = true
				if entry.OwnerID == actor.ID {
					own++
					if entry.PetTid == pet {
						return nil, Deny("pet already entered this room")
					}
				}
			}
			if own >= PetFightJoinMax || len(room.Pets) >= PetFightRoomMax || !members[actor.ID] && len(members) >= int(specialPetValues("room_role_max")[0]) {
				return nil, Deny("pet fight room participation limit")
			}
			count := Get(actor, Key(2115, pet))
			if count < 0 || count >= petFightFree+int64(len(petFightPaid)) {
				return nil, Deny("pet daily participation limit")
			}
			cost := int64(0)
			if count >= petFightFree {
				cost = petFightPaid[count-petFightFree]
			}
			hp, er := e.petFightHP(pet, Get(actor, Key(3071, pet)))
			if er != nil {
				return nil, er
			}
			if cost > 0 {
				if er = Spend(actor, e.Config.Constants.N("PET_FIGHT_JOIN_ITEM"), cost); er != nil {
					return nil, er
				}
			}
			room.Pets = append(room.Pets, PetFightPet{PetTid: pet, OwnerID: actor.ID, Index: int64(len(room.Pets)) + 1, Star: Get(actor, Key(3071, pet)), Account: actor.Account, Paid: cost, Day: (e.Sec() + 28800) / 86400, HP: hp})
			actor.Set(Key(2115, pet), count+1)
			actor.Set(1115, Get(actor, 1115)+1)
			if len(room.Pets) >= PetFightRoomMax {
				if er = e.petFightSettle(&l, room); er != nil {
					return nil, er
				}
			}
		}
		actor.Set(6115, p.Current)
		out = map[string]any{"roomInfo": PetFightRoomPublic(room), "joinList": returned, "award": award}
	default:
		return nil, Deny("unknown pet fight command")
	}
	// Refresh scores/settlement created by the final join in this same commit.
	actor.Set(3115, p.Score)
	actor.Set(5115, p.Settled)
	actor.Set(6115, p.Current)
	for _, id := range p.History {
		actor.Set(Key(7115, id), true)
	}
	clearPetFightHistory(actor, p.History)
	if op == "addPet" || beforeCurrent != Get(actor, 6115) || beforeSettled != Get(actor, 5115) || beforeScore != Get(actor, 3115) || len(returned) > 0 || len(award.IDs) > 0 {
		actor.Set(8115, Get(actor, 8115)+1)
	}
	if err = writePrivate(shared, "petFight:rooms", l); err != nil {
		return nil, fmt.Errorf("save pet fight world: %w", err)
	}
	return out, nil
}
