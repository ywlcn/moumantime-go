package storage

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// One coordinator per canonical directory, shared by all Store instances.
// Lock order is account(s) in sorted order, then gate. Scans take only gate.
// Authentication is independent and never acquires account/gate locks.
type jsonCoordinator struct {
	gate       sync.RWMutex
	auth       sync.Mutex
	accountsMu sync.Mutex
	accounts   map[string]*jsonAccountMutex
	pending    bool // guarded by gate; any failed journal publication/recovery blocks reads
}
type jsonAccountMutex struct {
	sync.Mutex
	refs int
}
type jsonDirectory struct {
	coordinator *jsonCoordinator
	refs        int
}

var jsonDirectories = struct {
	sync.Mutex
	entries map[string]*jsonDirectory
}{entries: map[string]*jsonDirectory{}}

func acquireJSONDirectory(dir string) (string, *jsonCoordinator, error) {
	path, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", nil, err
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	jsonDirectories.Lock()
	defer jsonDirectories.Unlock()
	d := jsonDirectories.entries[path]
	if d == nil {
		d = &jsonDirectory{coordinator: &jsonCoordinator{accounts: map[string]*jsonAccountMutex{}}}
		jsonDirectories.entries[path] = d
	}
	d.refs++
	return path, d.coordinator, nil
}
func releaseJSONDirectory(path string) {
	jsonDirectories.Lock()
	defer jsonDirectories.Unlock()
	if d := jsonDirectories.entries[path]; d != nil {
		d.refs--
		if d.refs == 0 {
			delete(jsonDirectories.entries, path)
		}
	}
}
func (c *jsonCoordinator) lockAccounts(accounts []string) func() {
	locks := make([]*jsonAccountMutex, 0, len(accounts))
	for _, account := range accounts {
		c.accountsMu.Lock()
		m := c.accounts[account]
		if m == nil {
			m = &jsonAccountMutex{}
			c.accounts[account] = m
		}
		m.refs++
		c.accountsMu.Unlock()
		m.Lock()
		locks = append(locks, m)
	}
	return func() {
		for i := len(locks) - 1; i >= 0; i-- {
			m := locks[i]
			m.Unlock()
			c.accountsMu.Lock()
			m.refs--
			if m.refs == 0 {
				delete(c.accounts, accounts[i])
			}
			c.accountsMu.Unlock()
		}
	}
}

// Caller must retain the returned gate until its complete consistent read/write.
func (s *Store) jsonExclusiveLock() (func(), error) {
	s.json.gate.Lock()
	if s.closed.Load() {
		s.json.gate.Unlock()
		return nil, errors.New("store closed")
	}
	if err := s.recoverMulti(); err != nil {
		s.json.pending = true
		s.json.gate.Unlock()
		return nil, err
	}
	s.json.pending = false
	return s.json.gate.Unlock, nil
}
func (s *Store) jsonAccountLock(account string) (func(), error) {
	release := s.json.lockAccounts([]string{account})
	for {
		s.json.gate.RLock()
		if s.closed.Load() {
			s.json.gate.RUnlock()
			release()
			return nil, errors.New("store closed")
		}
		if !s.json.pending {
			return func() { s.json.gate.RUnlock(); release() }, nil
		}
		s.json.gate.RUnlock()
		unlock, err := s.jsonExclusiveLock()
		if err != nil {
			release()
			return nil, err
		}
		unlock()
	}
}
