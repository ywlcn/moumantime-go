package gameplay

import (
	"encoding/json"
	"fmt"
	"maps"
	"shiguang/pkg/gameconfig"
	"shiguang/pkg/storage"
	"strconv"
	"strings"
)

func seaFleetClone(list []*SeaUnionSlot) ([]*SeaUnionSlot, error) {
	b, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	var copy []*SeaUnionSlot
	err = json.Unmarshal(b, &copy)
	return copy, err
}

// Local manifest policy uses the original count weights and one weighted extra
// reward pool. It does not rewrite config or manufacture inventory during refresh.
func (e *Engine) seaUnionManifest(r *storage.Role, slot int64, row gameconfig.Row) (*SeaShip, error) {
	row = maps.Clone(row)
	counts := strings.Split(fmt.Sprint(row["num"]), "|")
	if encoded, ok := row["numWeight"].(string); ok && encoded != "" {
		groups := strings.Split(encoded, "|")
		if len(groups) != len(counts) {
			return nil, Deny("sea weighted count shape")
		}
		for i, group := range groups {
			choices := []gameconfig.Row{}
			for _, part := range strings.Split(group, ";") {
				pair := strings.Split(part, "=")
				if len(pair) != 2 {
					return nil, Deny("sea weighted count syntax")
				}
				n, err := strconv.ParseInt(pair[0], 10, 64)
				if err != nil || n < 0 || n > 100 {
					return nil, Deny("sea weighted count out of bounds")
				}
				w, err := strconv.ParseInt(pair[1], 10, 64)
				if err != nil || w < 0 {
					return nil, Deny("sea count weight invalid")
				}
				choices = append(choices, gameconfig.Row{"num": n, "weight": w})
			}
			chosen, err := weightedSea(choices)
			if err != nil {
				return nil, err
			}
			counts[i] = fmt.Sprintf("%d:%d", chosen.N("num"), chosen.N("num"))
		}
	}
	pools := append([]any(nil), row.A("reward")...)
	extras, weights := row.A("randomReward"), row.A("randomRewardWeight")
	if len(extras) > 0 {
		ranges := strings.Split(fmt.Sprint(row["randomRewardNum"]), "|")
		if len(extras) != len(weights) || len(extras) != len(ranges) {
			return nil, Deny("sea extra pool shape")
		}
		choices := []gameconfig.Row{}
		for i := range extras {
			choices = append(choices, gameconfig.Row{"index": int64(i), "weight": weights[i]})
		}
		pick, err := weightedSea(choices)
		if err != nil {
			return nil, err
		}
		i := pick.N("index")
		pools = append(pools, extras[i])
		counts = append(counts, ranges[i])
	}
	row["reward"] = pools
	row["num"] = strings.Join(counts, "|")
	return e.seaShipFromReward(r, slot, row)
}

func (e *Engine) seaUnionRefresh(r *storage.Role, f *SeaUnionFleet, op string) error {
	if r.ID != f.Captain || f.StartTime > 0 {
		return Deny("only preparing captain controls fleet cargo")
	}
	if op == "stashUnionReward" || op == "restoreUnionReward" {
		if len(f.List) == 0 || f.List[0].ShipID != 8 {
			return Deny("fleet stash requires evolved ship")
		}
		current, err := seaFleetClone(f.List)
		if err != nil {
			return err
		}
		if op == "stashUnionReward" {
			f.Stash = current
			f.StashScore = f.Score
			return nil
		}
		if len(f.Stash) != len(f.List) {
			return Deny("fleet stash unavailable")
		}
		restored, err := seaFleetClone(f.Stash)
		if err != nil {
			return err
		}
		for i := range restored {
			restored[i].Members = append([]int64{}, f.List[i].Members...)
		}
		f.List, f.Stash = restored, current
		f.Score, f.StashScore = f.StashScore, f.Score
		return nil
	}
	cost := e.Config.Constants.N("SEA_TRADE_UNION_REFRESH_COST")
	if cost <= 0 {
		return Deny("fleet refresh fee unavailable")
	}
	if err := Spend(r, 171001, cost); err != nil {
		return err
	}
	count := f.RefreshCount + 1
	shipID := int64(7)
	threshold := e.Config.Constants.N("SEA_TRADE_UNION_SHIP_EVOLVE_REFRESH")
	if threshold <= 0 {
		return Deny("fleet evolution threshold missing")
	}
	if count >= threshold {
		shipID = 8
	}
	if f.GoldFleet {
		shipID = 6
	}
	list := []*SeaUnionSlot{}
	score := int64(0)
	for _, old := range f.List {
		kind := int64(2)
		if old.SlotID == 1 {
			kind = 1
		}
		if shipID == 8 {
			kind += 4
		}
		if f.GoldFleet {
			kind += 2
		}
		choices := []gameconfig.Row{}
		for _, candidate := range e.Config.Tables["SeaTradeShipReward"] {
			if candidate.N("ship") == shipID && candidate.N("type") == kind && (candidate.N("shipSlot") == 0 || candidate.N("shipSlot") == old.SlotID) {
				c := maps.Clone(candidate)
				if c.N("weight") == 0 {
					c["weight"] = int64(1)
				}
				choices = append(choices, c)
			}
		}
		row, err := weightedSea(choices)
		if err != nil {
			return err
		}
		ship, err := e.seaUnionManifest(r, old.SlotID, row)
		if err != nil {
			return err
		}
		for _, cargo := range ship.Cargo {
			score += e.Config.Get("SeaTradeReward", cargo.RewardID).N("scoreValue")
		}
		list = append(list, &SeaUnionSlot{SeaShip: ship, Members: append([]int64{}, old.Members...)})
	}
	f.List = list
	f.Score = score
	f.RefreshCount = min(count, threshold)
	return nil
}
