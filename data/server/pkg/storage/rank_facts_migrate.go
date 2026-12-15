package storage

import (
	"context"
	"encoding/json"
	"fmt"
)

// BackfillRankingFacts must run with every writer stopped on a candidate schema.
// The readiness marker remains false after any interruption. Re-running replaces
// the complete derived index atomically; source roles are never rewritten.
func (s *Store) BackfillRankingFacts(ctx context.Context, config RankingFactConfig) (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("ranking facts backfill requires MySQL")
	}
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS rank_facts_meta(id INT NOT NULL PRIMARY KEY,version INT NOT NULL,ready TINYINT NOT NULL,config LONGTEXT NOT NULL) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS role_rank_facts(account_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,kind VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,role_id BIGINT NOT NULL,server_id BIGINT NOT NULL,period BIGINT NOT NULL,union_id BIGINT NOT NULL,score BIGINT NOT NULL,sort_score BIGINT NOT NULL,eligible TINYINT NOT NULL,payload LONGTEXT NOT NULL,PRIMARY KEY(account_key,kind),CONSTRAINT fk_rank_fact_account FOREIGN KEY(account_key) REFERENCES roles(account_key) ON DELETE CASCADE,INDEX idx_rank_fact_scope(kind,server_id,period,eligible,sort_score,role_id),INDEX idx_rank_fact_global(kind,period,eligible,sort_score,role_id),INDEX idx_rank_fact_union(kind,server_id,period,union_id,eligible,role_id)) ENGINE=InnoDB`,
	}
	for _, query := range ddl {
		if _, err := s.db.ExecContext(ctx, query); err != nil {
			return 0, err
		}
	}
	var transactionalTables int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('roles','role_rank_facts','rank_facts_meta') AND engine='InnoDB'").Scan(&transactionalTables); err != nil {
		return 0, err
	}
	if transactionalTables != 3 {
		return 0, fmt.Errorf("ranking facts require InnoDB source and index tables")
	}
	var foreignKey int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.referential_constraints WHERE constraint_schema=DATABASE() AND table_name='role_rank_facts' AND constraint_name='fk_rank_fact_account'").Scan(&foreignKey); err != nil {
		return 0, err
	}
	if foreignKey == 0 {
		if _, err := s.db.ExecContext(ctx, "ALTER TABLE role_rank_facts ADD CONSTRAINT fk_rank_fact_account FOREIGN KEY(account_key) REFERENCES roles(account_key) ON DELETE CASCADE"); err != nil {
			return 0, err
		}
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return 0, err
	}
	if _, err = s.db.ExecContext(ctx, "INSERT INTO rank_facts_meta(id,version,ready,config) VALUES(1,?,0,?) ON DUPLICATE KEY UPDATE version=VALUES(version),ready=0,config=VALUES(config)", rankingFactsVersion, raw); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM role_rank_facts"); err != nil {
		return 0, err
	}
	last := ""
	count := 0
	for {
		rows, err := tx.QueryContext(ctx, "SELECT account_key,payload FROM roles WHERE account_key>? ORDER BY account_key LIMIT 100 FOR UPDATE", last)
		if err != nil {
			return 0, err
		}
		type entry struct {
			key string
			raw []byte
		}
		batch := []entry{}
		for rows.Next() {
			var entry entry
			if err = rows.Scan(&entry.key, &entry.raw); err != nil {
				rows.Close()
				return 0, err
			}
			batch = append(batch, entry)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return 0, err
		}
		if len(batch) == 0 {
			break
		}
		for _, entry := range batch {
			var role Role
			if err = json.Unmarshal(entry.raw, &role); err != nil {
				return 0, err
			}
			if accountKey(role.Account) != entry.key {
				return 0, fmt.Errorf("rank backfill account mismatch")
			}
			facts, err := extractRankingFacts(&role, &config)
			if err != nil {
				return 0, err
			}
			if err = applyRankingFacts(ctx, tx, entry.key, nil, facts); err != nil {
				return 0, err
			}
			count++
			last = entry.key
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE rank_facts_meta SET ready=1 WHERE id=1 AND version=?", rankingFactsVersion); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	s.rankingIndexes.Delete("internal:rank-facts-v1")
	return count, nil
}

func (s *Store) importRoleWithFacts(ctx context.Context, r *Role, payload []byte, mode *rankFactsMode) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "INSERT IGNORE INTO roles(account_key,role_id,payload,version) VALUES(?,?,?,1)", accountKey(r.Account), r.ID, payload)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n > 0 && mode.ready {
		facts, err := extractRankingFacts(r, mode.config)
		if err != nil {
			return 0, err
		}
		if err = applyRankingFacts(ctx, tx, accountKey(r.Account), nil, facts); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}
