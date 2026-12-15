package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Local schedule: immutable manifest and real passenger list depart after the
// original preparation duration. Cargo is split, never multiplied per claimant.
func (e *Engine) seaUnionDepart(f *SeaUnionFleet, g *UnionData) error {
	e.seaUnionGuardMaintenance(f, g)
	seaUnionRestorePassives(&f.Defense, f.DefensePassive)
	seaUnionRestorePassives(&f.CaptainDefense, f.CaptainPassive)
	f.Defense.Bonuses, f.Defense.EnemyBonuses = f.DefenseBonuses, f.DefenseEnemyBonuses
	f.CaptainDefense.Bonuses, f.CaptainDefense.EnemyBonuses = f.CaptainBonuses, f.CaptainEnemyBonuses
	if f.Captain == 0 || f.StartTime > 0 || e.Sec()*1000 < f.PrepareTime+e.Config.Constants.N("SEA_TRADE_SIGN_TIME")*1000 {
		return nil
	}
	if _, ok := g.Members[f.Captain]; !ok {
		return Deny("fleet captain left union; reassignment required")
	}
	f.Shares = map[int64]*Award{}
	f.Claimed = map[int64]bool{}
	duration := int64(0)
	for _, slot := range f.List {
		members := []int64{}
		for _, id := range slot.Members {
			if _, ok := g.Members[id]; ok {
				members = append(members, id)
			}
		}
		sort.Slice(members, func(i, j int) bool { return members[i] < members[j] })
		slot.Members = members
		if n := e.Config.Get("SeaTradeShip", slot.ShipID).N("time"); n > duration {
			duration = n
		}
		if len(members) == 0 {
			continue
		}
		for i, id := range members {
			share := NewAward()
			for j, key := range slot.AwardData.IDs {
				if j >= len(slot.AwardData.Counts) {
					return Deny("fleet manifest mismatch")
				}
				n := slot.AwardData.Counts[j] / int64(len(members))
				if int64(i) < slot.AwardData.Counts[j]%int64(len(members)) {
					n++
				}
				if n > 0 {
					share.IDs = append(share.IDs, key)
					share.Counts = append(share.Counts, n)
				}
			}
			seaUnionMergeShare(f.Shares, id, share)
		}
	}
	if duration <= 0 {
		return Deny("fleet voyage duration missing")
	}
	f.OriginalShares = f.Shares
	f.StartTime = f.PrepareTime + e.Config.Constants.N("SEA_TRADE_SIGN_TIME")*1000
	f.EndTime = f.StartTime + duration*1000
	for _, slot := range f.List {
		slot.StartTime = f.StartTime
		slot.EndTime = f.EndTime
	}
	return nil
}

func (e *Engine) seaUnionClaim(r *storage.Role, f *SeaUnionFleet, slotID int64) (any, error) {
	if f.StartTime == 0 || e.Sec()*1000 < f.EndTime {
		return nil, Deny("union voyage unfinished")
	}
	if slotID < 1 || slotID > int64(len(f.List)) {
		return nil, Deny("unknown union voyage slot")
	}
	slot := f.List[slotID-1]
	owned := false
	for _, id := range slot.Members {
		if id == r.ID {
			owned = true
		}
	}
	if !owned {
		return nil, Deny("union voyage reward owner mismatch")
	}
	result := map[string]any{"awardData": NewAward(), "battleList": f.Battles, "plunderedAwardData": seaUnionLostShare(f, r.ID)}
	if f.Claimed[r.ID] {
		return result, nil
	}
	share := f.Shares[r.ID]
	if share == nil {
		return nil, Deny("union voyage share missing")
	}
	award := NewAward()
	for i, key := range share.IDs {
		if key%100000 != 13005 || i >= len(share.Counts) {
			return nil, Deny("invalid persisted union cargo")
		}
		if err := e.Grant(r, award, key/100000, share.Counts[i]); err != nil {
			return nil, err
		}
	}
	f.Claimed[r.ID] = true
	result["awardData"] = award
	records, err := readPrivate[[]map[string]any](r, "sea:union:records")
	if err != nil {
		return nil, err
	}
	records = append(records, map[string]any{"uuid": f.UUID, "unionId": f.UnionID, "slotId": slotID, "shipId": slot.ShipID, "startTime": f.StartTime, "endTime": f.EndTime, "awardData": award, "plunderedAwardData": seaUnionLostShare(f, r.ID), "battleList": f.Battles, "captain": f.Captain, "list": f.List})
	limit := int(e.Config.Constants.N("SEA_TRADE_RECORD_MAX"))
	if limit < 1 {
		limit = 20
	}
	if len(records) > limit {
		records = records[len(records)-limit:]
	}
	if err = writePrivate(r, "sea:union:records", records); err != nil {
		return nil, err
	}
	return result, nil
}
