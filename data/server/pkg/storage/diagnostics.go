package storage

import "database/sql"

// DatabaseStats is a read-only load-test observer; it does not tune the pool.
func (s *Store) DatabaseStats() sql.DBStats {
	if s.db == nil {
		return sql.DBStats{}
	}
	return s.db.Stats()
}
