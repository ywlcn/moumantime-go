package storage

import (
	"database/sql"
	"errors"
	"time"
)

func (c Config) mysqlPoolLimits() (int, int, error) {
	open, idle := c.MySQLMaxOpenConns, c.MySQLMaxIdleConns
	if open == 0 {
		open = 10
	}
	if idle == 0 {
		idle = 5
	}
	if open < 1 || open > 128 || idle < 1 || idle > 128 || idle > open {
		return 0, 0, errors.New("invalid MySQL pool limits: require 1..128 and idle <= open; zero uses defaults 10/5")
	}
	return open, idle, nil
}

func configureMySQLPool(db *sql.DB, open, idle int) {
	db.SetMaxOpenConns(open)
	db.SetMaxIdleConns(idle)
	db.SetConnMaxLifetime(3 * time.Minute)
}
