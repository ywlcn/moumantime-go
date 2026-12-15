package gameplay

import "shiguang/pkg/storage"

type WarRankPrize struct {
	ID    int64 `json:"id" msgpack:"id"`
	Count int64 `json:"count" msgpack:"count"`
}
type WarRankRewardRow struct {
	Params        []int64          `json:"params" msgpack:"params"`
	Rewards       []WarRankPrize   `json:"rewards" msgpack:"rewards"`
	MasterRewards [][]WarRankPrize `json:"masterRewards" msgpack:"masterRewards"`
}
type WarRankRewardConfig struct {
	RankTidList []int64              `json:"rankTidList" msgpack:"rankTidList"`
	CfgList     [][]WarRankRewardRow `json:"cfgList" msgpack:"cfgList"`
	CenterAward [][]WarRankPrize     `json:"centerAward" msgpack:"centerAward"`
}

// Local single-tier schedule. This function describes rewards, never eligibility,
// scores or claims; settlement must use actual persisted battle evidence.
func (e *Engine) WarRankConfig(r *storage.Role, tier int64) (*WarRankRewardConfig, error) {
	if Get(r, Key(2004, 5006)) == 0 {
		return nil, Deny("war locked")
	}
	if tier != 0 && tier != 1 {
		return nil, Deny("unknown war reward tier")
	}
	if e.Config.Get("Item", 110365) == nil {
		return nil, Deny("war rank reward item missing")
	}
	prize := func(n int64) []WarRankPrize { return []WarRankPrize{{ID: 110365, Count: n}} }
	out := &WarRankRewardConfig{RankTidList: []int64{2101, 2102, 2103, 2111}, CfgList: [][]WarRankRewardRow{}, CenterAward: [][]WarRankPrize{prize(300000), prize(200000), prize(100000)}}
	for _, tid := range out.RankTidList {
		rows := []WarRankRewardRow{}
		for _, band := range [][3]int64{{1, 1, 100000}, {2, 10, 50000}, {11, 100, 10000}} {
			row := WarRankRewardRow{Params: []int64{band[0], band[1], 1, 100}, Rewards: prize(band[2]), MasterRewards: [][]WarRankPrize{}}
			if tid != 2111 {
				row.MasterRewards = [][]WarRankPrize{prize(2 * band[2]), prize(band[2])}
			}
			rows = append(rows, row)
		}
		out.CfgList = append(out.CfgList, rows)
	}
	return out, nil
}
