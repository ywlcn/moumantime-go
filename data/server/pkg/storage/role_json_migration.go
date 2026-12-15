package storage

import (
	"context"
	"errors"
)

type RoleJSONReport struct {
	PayloadType string `json:"payload_type"`
	Nullable    bool   `json:"nullable"`
	Rows        int64  `json:"rows"`
	InvalidRows int64  `json:"invalid_rows"`
	Changed     bool   `json:"changed"`
}

func (s *Store) inspectRoleJSON(ctx context.Context) (RoleJSONReport, error) {
	var report RoleJSONReport
	if s.db == nil {
		return report, errors.New("role JSON migration requires MySQL")
	}
	var nullable string
	err := s.db.QueryRowContext(ctx, "SELECT DATA_TYPE,IS_NULLABLE FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='roles' AND column_name='payload'").Scan(&report.PayloadType, &nullable)
	if err != nil {
		return report, errors.New("cannot inspect roles payload column")
	}
	if report.PayloadType != "longtext" && report.PayloadType != "json" {
		return report, errors.New("unsupported roles payload type: require LONGTEXT or JSON")
	}
	report.Nullable = nullable == "YES"
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(payload IS NULL OR JSON_VALID(payload)=0),0) FROM roles").Scan(&report.Rows, &report.InvalidRows)
	if err != nil {
		return report, errors.New("cannot validate role JSON rows")
	}
	if report.InvalidRows != 0 {
		return report, errors.New("role JSON validation failed: invalid or NULL rows exist")
	}
	return report, nil
}

// MigrateRoleJSON is an explicit maintenance operation, never called by startup.
// apply=false is read-only. Call with service writers stopped: MySQL DDL has an
// implicit commit, and cannot be rolled back with a normal SQL transaction.
// Driver errors are intentionally not wrapped: they may include payload text.
func (s *Store) MigrateRoleJSON(ctx context.Context, apply bool) (RoleJSONReport, error) {
	report, err := s.inspectRoleJSON(ctx)
	if err != nil || !apply || (report.PayloadType == "json" && !report.Nullable) {
		return report, err
	}
	if _, err = s.db.ExecContext(ctx, "ALTER TABLE roles MODIFY payload JSON NOT NULL"); err != nil {
		return report, errors.New("role JSON ALTER failed; inspect database diagnostics securely")
	}
	after, err := s.inspectRoleJSON(ctx)
	after.Changed = true
	if err != nil {
		return after, err
	}
	if after.PayloadType != "json" || after.Nullable || after.Rows != report.Rows {
		return after, errors.New("role JSON post-migration verification failed")
	}
	return after, nil
}
