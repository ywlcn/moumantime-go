package gameplay

import (
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
)

// Settled ownership belongs to the departing passenger, not current membership.
// The caller still authenticates and locks the actual actor and shared ledger.
func (e *Engine) seaUnionOwnedSettlement(shared, actor *storage.Role, op string, args gameconfig.Row) (any, bool, error) {
	if op == "getUnionBattleRecord" {
		out, err := seaUnionBattleRecords(shared, actor.ID)
		return out, true, err
	}
	if op == "getUnionTradeRecord" {
		records, err := readPrivate[[]map[string]any](actor, "sea:union:records")
		if records == nil {
			records = []map[string]any{}
		}
		return map[string]any{"unionList": records}, true, err
	}
	if op == "getUnionReward" || op == "getDonation" {
		archives, err := readPrivate[map[string]*SeaUnionFleet](shared, seaUnionArchiveKey)
		if err != nil {
			return nil, true, err
		}
		uuid, _ := args["uuid"].(string)
		if f := archives[uuid]; f != nil {
			var out any
			if op == "getDonation" {
				if f.Captain != actor.ID {
					return nil, true, Deny("archived donation owner mismatch")
				}
				award := NewAward()
				if f.Pending > 0 {
					if err = e.Grant(actor, award, 171001, f.Pending); err == nil {
						f.Pending = 0
					}
				}
				out = map[string]any{"awardData": award}
			} else {
				out, err = e.seaUnionClaim(actor, f, args.N("slotId"))
			}
			if err != nil {
				return nil, true, err
			}
			return out, true, writePrivate(shared, seaUnionArchiveKey, archives)
		}
	}
	if op != "getUnionReward" {
		return nil, false, nil
	}
	fleets, err := readPrivate[map[int64]*SeaUnionFleet](shared, seaUnionKey)
	if err != nil {
		return nil, true, err
	}
	uuid, _ := args["uuid"].(string)
	for _, f := range fleets {
		if f == nil || f.UUID != uuid || f.StartTime == 0 {
			continue
		}
		out, err := e.seaUnionClaim(actor, f, args.N("slotId"))
		if err != nil {
			return nil, true, err
		}
		err = writePrivate(shared, seaUnionKey, fleets)
		return out, true, err
	}
	return nil, false, nil
}
