package storage

import (
	"encoding/json"
	"sort"
	"time"
)

// Full RankingRoles scans every payload (~2s / 200MB on this shard). Keep the
// display snapshot warm long enough that idle UIs do not retrigger that scan.
const displayRankTTL = 60 * time.Second

type displayRankSnapshot struct {
	roles   []*Role
	expires time.Time
}
type displayRankRefresh struct {
	done     chan struct{}
	snapshot *displayRankSnapshot
	err      error
}

// DisplayRankingRoles is an explicitly stale-tolerant display API. Never use it
// for eligibility, matchmaking, settlement or rewards; those use RankingRoles.
// Each caller owns a deep copy. The cached committed snapshot is never exposed.
func (s *Store) DisplayRankingRoles() ([]*Role, error) {
	return s.displayRankingRoles(s.RankingRoles)
}

func (s *Store) displayRankingRoles(load func() ([]*Role, error)) ([]*Role, error) {
	roles, err := s.sharedDisplayRankingRoles(load)
	if err != nil {
		return nil, err
	}
	return cloneDisplayRoles(roles), nil
}

// sharedDisplayRankingRoles is package-private: its immutable objects must
// never escape a copying storage API.
func (s *Store) sharedDisplayRankingRoles(load func() ([]*Role, error)) ([]*Role, error) {
	s.displayRankMu.Lock()
	if cached := s.displayRank; cached != nil && time.Now().Before(cached.expires) {
		s.displayRankMu.Unlock()
		return cached.roles, nil
	}
	if flight := s.displayRankFlight; flight != nil {
		s.displayRankMu.Unlock()
		<-flight.done
		if flight.err != nil {
			return nil, flight.err
		}
		return flight.snapshot.roles, nil
	}
	flight := &displayRankRefresh{done: make(chan struct{})}
	s.displayRankFlight = flight
	s.displayRankMu.Unlock()
	roles, err := load()
	s.displayRankMu.Lock()
	flight.err = err
	if err == nil {
		flight.snapshot = &displayRankSnapshot{roles: roles, expires: time.Now().Add(displayRankTTL)}
		s.displayRank = flight.snapshot
	}
	s.displayRankFlight = nil
	close(flight.done)
	s.displayRankMu.Unlock()
	if err != nil {
		return nil, err
	}
	return flight.snapshot.roles, nil
}

const displayProjectionLimit = 64

type displayProjectionEntry struct {
	snapshot *displayRankSnapshot
	flight   *displayRankRefresh
}

func normalizedDisplayProjection(p RankingProjection) (RankingProjection, string) {
	normalize := func(keys []string) []string {
		out := append([]string{}, keys...)
		sort.Strings(out)
		n := 0
		for _, key := range out {
			if n == 0 || out[n-1] != key {
				out[n] = key
				n++
			}
		}
		return out[:n]
	}
	p = RankingProjection{Attributes: normalize(p.Attributes), State: normalize(p.State), Data: normalize(p.Data)}
	key, _ := json.Marshal(p)
	return p, string(key)
}

// DisplayRankingProjection caches only the requested committed fields. Each
// normalized projection has its own two-second TTL and coalesced SQL fill.
// Authoritative FreshRankingProjection and the legacy display API are separate.
func (s *Store) DisplayRankingProjection(p RankingProjection) ([]*Role, error) {
	return s.displayRankingProjection(p, s.FreshRankingProjection)
}

func (s *Store) displayRankingProjection(p RankingProjection, load func(RankingProjection) ([]*Role, error)) ([]*Role, error) {
	p, key := normalizedDisplayProjection(p)
	for {
		s.displayRankMu.Lock()
		if s.displayProjections == nil {
			s.displayProjections = map[string]*displayProjectionEntry{}
		}
		if entry := s.displayProjections[key]; entry != nil {
			if cached := entry.snapshot; cached != nil && time.Now().Before(cached.expires) {
				s.displayRankMu.Unlock()
				return cloneDisplayRoles(cached.roles), nil
			}
			if flight := entry.flight; flight != nil {
				s.displayRankMu.Unlock()
				<-flight.done
				if flight.err != nil {
					return nil, flight.err
				}
				return cloneDisplayRoles(flight.snapshot.roles), nil
			}
			delete(s.displayProjections, key)
		}
		if len(s.displayProjections) >= displayProjectionLimit {
			var oldestKey string
			var oldest *displayRankSnapshot
			var wait *displayRankRefresh
			for k, e := range s.displayProjections {
				if e.flight != nil {
					wait = e.flight
					continue
				}
				if oldest == nil || e.snapshot.expires.Before(oldest.expires) {
					oldestKey, oldest = k, e.snapshot
				}
			}
			if oldest == nil {
				s.displayRankMu.Unlock()
				<-wait.done
				continue
			}
			delete(s.displayProjections, oldestKey)
		}
		flight := &displayRankRefresh{done: make(chan struct{})}
		entry := &displayProjectionEntry{flight: flight}
		s.displayProjections[key] = entry
		s.displayRankMu.Unlock()
		roles, err := load(p)
		s.displayRankMu.Lock()
		flight.err = err
		if err == nil {
			flight.snapshot = &displayRankSnapshot{roles: roles, expires: time.Now().Add(displayRankTTL)}
			entry.snapshot = flight.snapshot
			entry.flight = nil
		} else {
			delete(s.displayProjections, key)
		}
		close(flight.done)
		s.displayRankMu.Unlock()
		if err != nil {
			return nil, err
		}
		return cloneDisplayRoles(flight.snapshot.roles), nil
	}
}

func cloneDisplayRoles(roles []*Role) []*Role {
	out := make([]*Role, len(roles))
	for i, r := range roles {
		c := *r
		if r.Attributes != nil {
			c.Attributes = cloneDisplayValue(r.Attributes).(map[string]any)
		}
		if r.State != nil {
			c.State = make(map[string]int64, len(r.State))
			for k, v := range r.State {
				c.State[k] = v
			}
		}
		if r.Data != nil {
			c.Data = make(map[string]json.RawMessage, len(r.Data))
			for k, v := range r.Data {
				c.Data[k] = append(json.RawMessage(nil), v...)
			}
		}
		out[i] = &c
	}
	return out
}

// RankingRoles JSON decoding restricts mutable attribute values to these two
// containers; scalar strings, numbers, booleans and nil are immutable values.
func cloneDisplayValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = cloneDisplayValue(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = cloneDisplayValue(x)
		}
		return out
	default:
		return value
	}
}
