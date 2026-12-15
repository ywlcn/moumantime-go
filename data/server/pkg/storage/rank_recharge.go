package storage

import (
	"context"
	"encoding/json"
	"time"
)

// ActivityRechargeCount excludes the actor: its current transaction contributes
// the actor's own eligibility separately, avoiding a stale self contribution.
func (s *Store) ActivityRechargeCount(server, period, union, excludeID int64) (int64, error) {
	if server <= 0 || period <= 0 || union <= 0 {
		return 0, nil
	}
	if s.db == nil {
		rows, err := s.FreshRankingProjection(RankingProjection{Attributes: []string{"1061"}, Data: []string{"activity:802"}})
		if err != nil {
			return 0, err
		}
		var count int64
		for _, r := range rows {
			if r.ID == excludeID {
				continue
			}
			n, _ := r.Attributes["1061"].(float64)
			if int64(n) != server {
				continue
			}
			var p struct {
				Period, Union, Recharge int64
				Joined                  bool
			}
			if raw := r.Data["activity:802"]; len(raw) > 0 {
				if err = json.Unmarshal(raw, &p); err != nil {
					return 0, err
				}
			}
			if p.Period == period && p.Union == union && p.Joined && p.Recharge > 0 {
				count++
			}
		}
		return count, nil
	}
	indexed, err := s.hasRankingIndexes()
	if err != nil {
		return 0, err
	}
	query := "SELECT COUNT(*) FROM roles WHERE rank_server=? AND rank_a802_period=? AND rank_a802_union=? AND rank_a802_joined=1 AND rank_a802_recharge>0 AND role_id>0 AND role_id<>?"
	if !indexed {
		// Legacy schemas remain compatible, but this fallback is not indexed.
		query = "SELECT COUNT(*) FROM roles WHERE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes.\"1061\"')) AS SIGNED)=? AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data.\"activity:802\".Period')) AS SIGNED)=? AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data.\"activity:802\".Union')) AS SIGNED)=? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data.\"activity:802\".Joined'))='true' AND CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data.\"activity:802\".Recharge')) AS SIGNED)>0 AND role_id>0 AND role_id<>?"
	}
	// System accounts never participate even if a damaged ledger has role data.
	query += " AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account'))<>'' AND LEFT(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.account')),1)<>?"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int64
	err = s.db.QueryRowContext(ctx, query, server, period, union, excludeID, "\x00").Scan(&count)
	return count, err
}
