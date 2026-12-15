package storage

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

const rankingFactsVersion = 1

// RankFactDefinition describes an existing configured numeric leaderboard.
// Special monster rankings retain their dedicated day-aware query.
type RankFactDefinition struct {
	ID, Attribute, InitialAttribute, Minimum int64
	Ascending                                bool
}
type RankingFactConfig struct{ Ranks []RankFactDefinition }
type rankFactsMode struct {
	once   sync.Once
	config *RankingFactConfig
	ready  bool
	err    error
}

// Missing schemas keep legacy writes available, but fact consumers refuse.
// Migration is explicitly offline; reopen every Store after backfill.
func (s *Store) rankingFactsMode() (*rankFactsMode, error) {
	if s.db == nil {
		return nil, nil
	}
	value, _ := s.rankingIndexes.LoadOrStore("internal:rank-facts-v1", &rankFactsMode{})
	mode := value.(*rankFactsMode)
	mode.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var exists int
		if mode.err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='rank_facts_meta'").Scan(&exists); mode.err != nil || exists == 0 {
			return
		}
		var version int
		var ready bool
		var raw []byte
		if mode.err = s.db.QueryRowContext(ctx, "SELECT version,ready,config FROM rank_facts_meta WHERE id=1").Scan(&version, &ready, &raw); mode.err != nil {
			return
		}
		if version != rankingFactsVersion || !ready {
			mode.err = errors.New("ranking facts migration/backfill incomplete")
			return
		}
		var config RankingFactConfig
		if mode.err = json.Unmarshal(raw, &config); mode.err != nil {
			return
		}
		mode.config = &config
		mode.ready = true
	})
	if mode.err != nil {
		s.rankingIndexes.CompareAndDelete("internal:rank-facts-v1", mode)
	}
	return mode, mode.err
}

func (s *Store) requireRankingFacts() error {
	if s.db == nil {
		return nil
	}
	mode, err := s.rankingFactsMode()
	if err != nil {
		return err
	}
	if mode == nil || !mode.ready {
		return errors.New("ranking facts require explicit candidate migration and completed backfill")
	}
	return nil
}
