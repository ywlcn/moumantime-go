package storage

import (
	"context"
	"fmt"
	"time"
)

var rankIndexColumns = []struct{ name, expression string }{
	{"rank_server", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."1061"')) AS SIGNED)) STORED`},
	{"rank_a802_period", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."activity:802".Period')) AS SIGNED)) STORED`},
	{"rank_a802_union", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."activity:802".Union')) AS SIGNED)) STORED`},
	{"rank_a802_joined", `TINYINT GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."activity:802".Joined')) = 'true') STORED`},
	{"rank_a802_recharge", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."activity:802".Recharge')) AS SIGNED)) STORED`},
	{"rank_monster_day", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."2077"')) AS SIGNED)) STORED`},
	{"rank_monster_damage", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."3077"')) AS SIGNED)) STORED`},
	{"rank_monster_previous_day", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.state."monster:previous-day"')) AS SIGNED)) STORED`},
	{"rank_monster_previous_damage", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.state."monster:previous-damage"')) AS SIGNED)) STORED`},
	{"rank_role_name", `VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."7001"'))) STORED`},
	{"rank_rocket_period", `BIGINT GENERATED ALWAYS AS (CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."rocket-qualification:v1".Period')) AS SIGNED)) STORED`},
	{"rank_rocket_sort_score", `BIGINT GENERATED ALWAYS AS (-CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.data."rocket-qualification:v1".Score')) AS SIGNED)) STORED`},
	{"rank_rocket_unlocked", `TINYINT GENERATED ALWAYS AS (CASE JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."803402004"')) WHEN 'true' THEN 1 WHEN 'false' THEN 0 ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload,'$.attributes."803402004"')) AS SIGNED)>0 END) STORED`},
	{"rank_sage_titles", `TINYINT GENERATED ALWAYS AS (JSON_CONTAINS_PATH(payload,'one','$.data."sage:titles"')) STORED`},
}

var rankingIndexes = []struct{ name, columns string }{
	{"idx_rank_a802_recharge", "rank_server,rank_a802_period,rank_a802_union,rank_a802_joined,rank_a802_recharge,role_id"},
	{"idx_rank_server", "rank_server,role_id"},
	{"idx_rank_monster", "rank_monster_day,rank_monster_damage,role_id"},
	{"idx_rank_monster_previous", "rank_monster_previous_day,rank_monster_previous_damage,role_id"},
	{"idx_rank_role_name", "rank_server,rank_role_name,role_id"},
	{"idx_rank_rocket_pioneers", "rank_server,rank_rocket_period,rank_rocket_unlocked,rank_rocket_sort_score,role_id"},
	{"idx_rank_sage_titles", "rank_server,rank_sage_titles,role_id"},
}

// MigrateRankingIndexes is called only by the explicit offline migration CLI.
// No service startup or read path performs ALTER TABLE.
func (s *Store) MigrateRankingIndexes(ctx context.Context) error {
	if s.db == nil {
		return fmt.Errorf("ranking indexes require MySQL")
	}
	for _, column := range rankIndexColumns {
		var exists int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='roles' AND column_name=?", column.name).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := s.db.ExecContext(ctx, "ALTER TABLE roles ADD COLUMN "+column.name+" "+column.expression); err != nil {
				return fmt.Errorf("add %s: %w", column.name, err)
			}
		}
	}
	for _, index := range rankingIndexes {
		var exists int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='roles' AND index_name=?", index.name).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := s.db.ExecContext(ctx, "ALTER TABLE roles ADD INDEX "+index.name+"("+index.columns+")"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) hasRankingIndexes() (bool, error) {
	s.rankingSchemaOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var count int
		s.rankingSchemaErr = s.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT column_name) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='roles' AND index_name='idx_rank_a802_recharge'").Scan(&count)
		s.rankingSchemaReady = count == 6 && s.rankingSchemaErr == nil
	})
	return s.rankingSchemaReady, s.rankingSchemaErr
}
