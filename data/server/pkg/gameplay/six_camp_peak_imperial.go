package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
)

// Lazy local settlement: first transaction at/after PREPARE + 120h freezes
// actual conquered title cities and the current, entered, qualified guild leader.
// This does not reconstruct historical leaders or grant any rank/asset reward.
func (e *Engine) sixCampPeakFinalizeImperial(shared *storage.Role, v *SixCampPeakMapState, players map[string]*storage.Role) error {
	cutoff := v.Period + 144*3600
	if e.Sec() < cutoff {
		return nil
	}
	st, err := readPrivate[*SixCampPeakWorld](shared, "six-camp-peak:world")
	if err != nil {
		return err
	}
	if st == nil || st.Period != v.Period || st.FrozenAt == 0 || st.ImperialSettledAt != 0 {
		return nil
	}
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	records := []SixCampPeakImperialRecord{}
	for _, city := range e.Config.Tables["SixCampCity"] {
		if city.N("type") != 4 && city.N("type") != 5 {
			continue
		}
		var tileID int64
		for _, row := range e.Config.Tables["SixCampTile"] {
			if row.N("mapType") == 2 && row.N("city") == city.N("tid") && (tileID == 0 || row.N("tid") < tileID) {
				tileID = row.N("tid")
			}
		}
		tile := v.Tiles[tileID]
		if tile == nil || tile.Camp < 101 || tile.Camp > 112 {
			continue
		}
		i := tile.Camp - 101
		if i >= int64(len(st.Candidates)) {
			continue
		}
		candidate := st.Candidates[i]
		guild := u.Guilds[candidate.UnionID]
		if guild == nil || guild.Leader <= 0 {
			continue
		}
		eligible := false
		for _, id := range candidate.Members {
			if id == guild.Leader {
				eligible = true
				break
			}
		}
		if !eligible {
			continue
		}
		entry, entered := v.Entered[guild.Leader]
		member, joined := guild.Members[guild.Leader]
		if !entered || !joined || entry.Union != guild.ID || entry.Account != member.Account {
			continue
		}
		role := players[entry.Account]
		if role == nil || role.ID != guild.Leader {
			return Deny("peak sovereign identity changed; retry")
		}
		records = append(records, SixCampPeakImperialRecord{CityTid: city.N("tid"), UnionID: guild.ID, PlayerID: role.ID, OccupyTime: cutoff})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].CityTid < records[j].CityTid })
	st.Records = records
	st.ImperialSettledAt = cutoff
	return writePrivate(shared, "six-camp-peak:world", st)
}
