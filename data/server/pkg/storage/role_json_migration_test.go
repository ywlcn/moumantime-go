package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
)

type roleJSONConnector struct {
	kind     string
	nullable string
	invalid  int64
	alters   int
	fail     bool
}

func (c *roleJSONConnector) Connect(context.Context) (driver.Conn, error) { return c, nil }
func (c *roleJSONConnector) Driver() driver.Driver                        { return poolTestDriver{} }
func (c *roleJSONConnector) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unused") }
func (c *roleJSONConnector) Close() error                                 { return nil }
func (c *roleJSONConnector) Begin() (driver.Tx, error)                    { return nil, errors.New("unused") }

type roleJSONRows struct {
	values []driver.Value
	done   bool
}

func (r *roleJSONRows) Columns() []string { return []string{"first", "second"} }
func (r *roleJSONRows) Close() error      { return nil }
func (r *roleJSONRows) Next(out []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(out, r.values)
	r.done = true
	return nil
}
func (c *roleJSONConnector) QueryContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.HasPrefix(q, "SELECT DATA_TYPE") {
		return &roleJSONRows{values: []driver.Value{c.kind, c.nullable}}, nil
	}
	if strings.HasPrefix(q, "SELECT COUNT(*)") {
		return &roleJSONRows{values: []driver.Value{int64(152), c.invalid}}, nil
	}
	return nil, errors.New("unexpected query")
}
func (c *roleJSONConnector) ExecContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Result, error) {
	if q != "ALTER TABLE roles MODIFY payload JSON NOT NULL" {
		return nil, errors.New("unexpected DDL")
	}
	c.alters++
	if c.fail {
		return nil, errors.New("secret-payload-and-password")
	}
	c.kind, c.nullable = "json", "NO"
	return driver.RowsAffected(0), nil
}
func TestRoleJSONMigration(t *testing.T) {
	for _, tc := range []struct {
		name, kind           string
		invalid              int64
		apply, fail, wantErr bool
		alters               int
	}{
		{"check", "longtext", 0, false, false, false, 0},
		{"apply", "longtext", 0, true, false, false, 1},
		{"already-json", "json", 0, true, false, false, 0},
		{"invalid-check", "longtext", 1, false, false, true, 0},
		{"invalid-apply", "longtext", 1, true, false, true, 0},
		{"unsupported", "blob", 0, true, false, true, 0},
		{"ddl-failure", "longtext", 0, true, true, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &roleJSONConnector{kind: tc.kind, nullable: "NO", invalid: tc.invalid, fail: tc.fail}
			db := sql.OpenDB(c)
			defer db.Close()
			s := &Store{db: db}
			r, err := s.MigrateRoleJSON(context.Background(), tc.apply)
			if (err != nil) != tc.wantErr || c.alters != tc.alters {
				t.Fatalf("report=%+v err=%v alters=%d", r, err, c.alters)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatal("driver detail leaked")
			}
			if tc.apply && !tc.wantErr {
				if _, err = s.MigrateRoleJSON(context.Background(), true); err != nil || c.alters != tc.alters {
					t.Fatal("not idempotent", err)
				}
			}
		})
	}
	if _, err := (&Store{}).MigrateRoleJSON(context.Background(), true); err == nil {
		t.Fatal("JSON backend accepted")
	}
}
