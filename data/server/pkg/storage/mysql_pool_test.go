package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type poolTestConnector struct{}
type poolTestDriver struct{}
type poolTestConn struct{}

func (poolTestConnector) Connect(context.Context) (driver.Conn, error) { return poolTestConn{}, nil }
func (poolTestConnector) Driver() driver.Driver                        { return poolTestDriver{} }
func (poolTestDriver) Open(string) (driver.Conn, error)                { return poolTestConn{}, nil }
func (poolTestConn) Prepare(string) (driver.Stmt, error)               { return nil, errors.New("unused") }
func (poolTestConn) Close() error                                      { return nil }
func (poolTestConn) Begin() (driver.Tx, error)                         { return nil, errors.New("unused") }

func TestMySQLPoolLimitsAndStats(t *testing.T) {
	for _, tc := range []struct{ open, idle, wantOpen, wantIdle int }{{0, 0, 10, 5}, {32, 0, 32, 5}, {32, 16, 32, 16}, {1, 1, 1, 1}, {128, 128, 128, 128}} {
		open, idle, err := (Config{MySQLMaxOpenConns: tc.open, MySQLMaxIdleConns: tc.idle}).mysqlPoolLimits()
		if err != nil || open != tc.wantOpen || idle != tc.wantIdle {
			t.Fatalf("%+v => %d/%d %v", tc, open, idle, err)
		}
		db := sql.OpenDB(poolTestConnector{})
		configureMySQLPool(db, open, idle)
		conns := make([]*sql.Conn, 0, open)
		for i := 0; i < open; i++ {
			c, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			conns = append(conns, c)
		}
		if stats := db.Stats(); stats.MaxOpenConnections != open || stats.InUse != open {
			t.Fatal(stats)
		}
		for _, c := range conns {
			c.Close()
		}
		if stats := db.Stats(); stats.Idle != idle || stats.OpenConnections != idle {
			t.Fatal(stats)
		}
		db.Close()
	}
	for _, c := range []Config{{MySQLMaxOpenConns: -1}, {MySQLMaxIdleConns: -1}, {MySQLMaxOpenConns: 129}, {MySQLMaxIdleConns: 129}, {MySQLMaxOpenConns: 3}, {MySQLMaxOpenConns: 10, MySQLMaxIdleConns: 11}} {
		c.MySQLPassword = "must-not-appear"
		if _, _, err := c.mysqlPoolLimits(); err == nil || strings.Contains(err.Error(), c.MySQLPassword) {
			t.Fatalf("accepted %+v", c)
		}
	}
	path := filepath.Join(t.TempDir(), "invalid-pool.json")
	if err := os.WriteFile(path, []byte(`{"mysql_max_open_conns":129,"mysql_password":"must-not-appear"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenConfig(path); err == nil || !strings.Contains(err.Error(), "pool limits") || strings.Contains(err.Error(), "must-not-appear") {
		t.Fatal("pool validation must precede connecting and redact credentials", err)
	}
}
