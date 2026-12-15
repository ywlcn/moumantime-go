package storage

import (
	"context"
	"database/sql"
	"strings"
)

// applyRankingFacts writes only changed kinds in the same role transaction.
// No-op role changes generate no DELETE/INSERT statements for facts.
func applyRankingFacts(ctx context.Context, tx *sql.Tx, key string, before, after map[string]rankFact) error {
	removed, changed := rankingFactsDelta(before, after)
	if len(removed) > 0 {
		args := []any{key}
		for _, kind := range removed {
			args = append(args, kind)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM role_rank_facts WHERE account_key=? AND kind IN ("+strings.TrimSuffix(strings.Repeat("?,", len(removed)), ",")+")", args...); err != nil {
			return err
		}
	}
	for start := 0; start < len(changed); start += 64 {
		batch := changed[start:min(start+64, len(changed))]
		args := make([]any, 0, len(batch)*10)
		for _, fact := range batch {
			args = append(args, key, fact.Kind, fact.RoleID, fact.Server, fact.Period, fact.Union, fact.Score, fact.SortScore, fact.Eligible, fact.Payload)
		}
		query := "INSERT INTO role_rank_facts(account_key,kind,role_id,server_id,period,union_id,score,sort_score,eligible,payload) VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?,?,?,?),", len(batch)), ",") + " ON DUPLICATE KEY UPDATE role_id=VALUES(role_id),server_id=VALUES(server_id),period=VALUES(period),union_id=VALUES(union_id),score=VALUES(score),sort_score=VALUES(sort_score),eligible=VALUES(eligible),payload=VALUES(payload)"
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}
	return nil
}
