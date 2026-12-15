package gameplay

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// The native fixed board sizes remain fixed. Choice lists may grow without
// renumbering the old choices; both UI configuration and settlement use these.
//
//go:embed catalogs/activity_reward_pools.json
var activityRewardPoolsJSON []byte

type activityPoolEntry struct {
	Weight  int64
	Rewards []ActivityPrize
}

var activityRewardPools = mustLoadActivityRewardPools()

func mustLoadActivityRewardPools() map[string][]activityPoolEntry {
	var pools map[string][]activityPoolEntry
	dec := json.NewDecoder(bytes.NewReader(activityRewardPoolsJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pools); err != nil {
		panic(fmt.Errorf("activity reward pools: %w", err))
	}
	for name, rows := range pools {
		if name == "" || len(rows) == 0 {
			panic("empty activity reward pool")
		}
		for _, row := range rows {
			if row.Weight < 0 || len(row.Rewards) == 0 {
				panic("invalid activity pool entry")
			}
			for _, p := range row.Rewards {
				if p.Item <= 0 || p.Count <= 0 || p.Count > 1000000000 {
					panic("invalid activity pool prize")
				}
			}
			if name != "wheel" && len(row.Rewards) != 1 {
				panic("single-prize activity pool expected: " + name)
			}
		}
	}
	for _, name := range []string{"lion.common", "lion.rare", "wheel", "hunting.common", "hunting.big", "rabbit.common", "rabbit.big", "kyoto.shot", "kyoto.choice", "muster.choice"} {
		if len(pools[name]) == 0 {
			panic("missing activity reward pool: " + name)
		}
	}
	for _, name := range []string{"sea.slot0", "sea.slot1", "sea.slot2", "sea.slot3", "laurel.quality", "laurel.coins"} {
		if len(pools[name]) == 0 {
			panic("missing activity reward pool: " + name)
		}
	}
	if len(pools["sea.slot2"]) != 1 || len(pools["sea.slot3"]) != 1 || len(pools["laurel.quality"]) != 5 || len(pools["laurel.coins"]) != 5 {
		panic("native fixed reward slot count changed")
	}
	if len(pools["lion.common"]) != 8 || len(pools["wheel"]) != 8 {
		panic("native activity board must have eight slots")
	}
	for _, name := range []string{"hunting.common", "rabbit.common", "kyoto.shot"} {
		if len(pools[name]) != 1 {
			panic("single fixed activity reward expected: " + name)
		}
	}
	for i, row := range pools["wheel"] {
		if i > 0 && len(row.Rewards) != 1 {
			panic("wheel ordinary slot must contain one prize")
		}
	}
	for _, name := range []string{"wheel", "lion.common"} {
		total := int64(0)
		for _, row := range pools[name] {
			total += row.Weight
		}
		if total <= 0 || total > 1000000 {
			panic("invalid activity pool total weight")
		}
	}
	return pools
}

func activityPoolPrize(name string, index int64) (ActivityPrize, error) {
	rows := activityRewardPools[name]
	if index < 0 || index >= int64(len(rows)) || len(rows[index].Rewards) != 1 {
		return ActivityPrize{}, Deny("invalid activity reward choice")
	}
	return rows[index].Rewards[0], nil
}

func activityPoolString(name, separator string) string {
	parts := []string{}
	for _, row := range activityRewardPools[name] {
		p := row.Rewards[0]
		parts = append(parts, fmt.Sprintf("%d=%d", p.Item, p.Count))
	}
	return strings.Join(parts, separator)
}

func activityPrizeString(prizes []ActivityPrize, separator string) string {
	parts := []string{}
	for _, p := range prizes {
		parts = append(parts, fmt.Sprintf("%d=%d", p.Item, p.Count))
	}
	return strings.Join(parts, separator)
}

func activityPoolRoll(name string) (int64, error) {
	rows := activityRewardPools[name]
	total := int64(0)
	for _, r := range rows {
		total += r.Weight
	}
	if total <= 0 || total > 1000000 {
		return 0, Deny("invalid activity pool weight")
	}
	roll, err := randomBelow(total)
	if err != nil {
		return 0, err
	}
	for i, r := range rows {
		roll -= r.Weight
		if roll < 0 {
			return int64(i), nil
		}
	}
	return 0, Deny("invalid activity reward roll")
}
