package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/redis/go-redis/v9"
)

type Role struct {
	ID         int64          `json:"id"`
	Account    string         `json:"account"`
	Attributes map[string]any `json:"attributes"`
	// Server-owned metadata is persisted with the role but never sent as client attributes.
	State map[string]int64 `json:"state,omitempty"`
	// Structured server-only state (matches, bounded history); shares the role transaction.
	Data map[string]json.RawMessage `json:"data,omitempty"`
	// Request-local derived caches. Cleared when an attribute value changes.
	Scratch map[string]any `json:"-"`
	// Effect lists stay valid across derived attribute writes. Sync clears them.
	EffectMemo map[string]any `json:"-"`
	// Revision advances only when a stored attribute value changes.
	Revision int64 `json:"-"`
	// Records advances when a private record actually changes.
	Records int64 `json:"-"`
	// SyncValid records the last completed reconciliation for an unchanged role.
	SyncValid      bool   `json:"-"`
	SyncedRevision int64  `json:"-"`
	SyncedSec      int64  `json:"-"`
	SyncedStamp    uint64 `json:"-"`
	// DerivedStamp matches role data after the last combat and power rebuild.
	// Wallet ticks do not clear it, so the next request can reuse those stats.
	DerivedStamp uint64 `json:"-"`
	DerivedSec   int64  `json:"-"`
	// UnlockSyncedSec is the last second that ran module/task unlock passes.
	// Wallet ticks reuse combat within the second and do not need that scan.
	UnlockSyncedSec int64 `json:"-"`
	// DirtyAttrs records attribute ids changed in the current request when set.
	// Hot paths use it instead of Snapshot+diff over the whole bag.
	DirtyAttrs map[int64]struct{} `json:"-"`
}

// RetainEffectMemo reports attribute writes that cannot change combat effect lists.
// Wallet and derived-output updates happen on every production tick; dropping the
// lists there makes every giant rebuild the same bonuses.
var RetainEffectMemo func(id int64) bool

type Store struct {
	rankingSchemaOnce  sync.Once
	rankingSchemaReady bool
	rankingSchemaErr   error
	rankingIndexes     sync.Map
	displayRankMu      sync.Mutex
	displayRank        *displayRankSnapshot
	displayRankFlight  *displayRankRefresh
	displayProjections map[string]*displayProjectionEntry
	json               *jsonCoordinator
	closeOnce          sync.Once
	closed             atomic.Bool
	dir                string
	db                 *sql.DB
	cache              *redis.Client
	cacheNamespace     string
	liveRoles          sync.Map
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path, coordinator, err := acquireJSONDirectory(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{dir: path, json: coordinator}
	unlock, err := s.jsonExclusiveLock()
	if err != nil {
		releaseJSONDirectory(path)
		return nil, err
	}
	unlock()
	return s, nil
}
func (s *Store) file(account string) string {
	sum := sha256.Sum256([]byte(account))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:])+".json")
}

// Transaction works on a decoded private copy. Failed writes never publish state.
func (s *Store) Transaction(account string, init func() *Role, change func(*Role) error) (*Role, error) {
	return s.transaction(account, init, change, false)
}

// TransactionIfChanged runs the complete transaction but omits payload writes
// when its final JSON state is unchanged (including object-key reordering).
// No time or balance is deferred.
func (s *Store) TransactionIfChanged(account string, init func() *Role, change func(*Role) error) (*Role, error) {
	return s.transaction(account, init, change, true)
}

func (s *Store) transaction(account string, init func() *Role, change func(*Role) error, skipUnchanged bool) (*Role, error) {
	if s.db != nil {
		return s.sqlTransactionMode(account, init, change, skipUnchanged)
	}
	unlock, err := s.jsonAccountLock(account)
	if err != nil {
		return nil, err
	}
	defer unlock()
	p := s.file(account)
	r := new(Role)
	b, err := os.ReadFile(p)
	created := false
	if os.IsNotExist(err) {
		r = init()
		created = true
	} else if err != nil {
		return nil, err
	} else if err = json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	var before *Role
	if skipUnchanged && !created {
		before = clonePersistView(r)
	}
	if err = change(r); err != nil {
		return nil, err
	}
	if before != nil && persistEqual(before, r) {
		return r, nil
	}
	b, err = json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(s.dir, "role-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err = renameCommittedFile(tmp.Name(), p); err != nil {
		return nil, err
	}
	return r, nil
}
func (r *Role) Set(id int64, v any) {
	if r.Attributes == nil {
		r.Attributes = map[string]any{}
	}
	key := strconv.FormatInt(id, 10)
	if old, ok := r.Attributes[key]; ok && sameStoredValue(old, v) {
		return
	}
	r.Attributes[key] = v
	r.Scratch = nil
	r.Revision++
	r.SyncValid = false
	if r.DirtyAttrs != nil {
		r.DirtyAttrs[id] = struct{}{}
	}
	if RetainEffectMemo == nil || !RetainEffectMemo(id) {
		r.EffectMemo = nil
		r.DerivedStamp = 0
	}
}
func sameStoredValue(a, b any) bool {
	if sameStoredNumber(a, b) {
		return true
	}
	ab, aok := a.(bool)
	bb, bok := b.(bool)
	return aok && bok && ab == bb
}
func sameStoredNumber(a, b any) bool {
	ai, aok := storedInteger(a)
	bi, bok := storedInteger(b)
	return aok && bok && ai == bi
}
func storedInteger(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n > 9007199254740991 || n < -9007199254740991 {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}
func (r *Role) Snapshot() ([]any, error) {
	ids := make([]int64, 0, len(r.Attributes))
	for k := range r.Attributes {
		id, e := strconv.ParseInt(k, 10, 64)
		if e != nil {
			return nil, fmt.Errorf("bad attribute: %w", e)
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	a := make([]any, 0, len(ids)*2)
	for _, id := range ids {
		var wireID any = id
		// Original AttrId uses decimal strings once the sub-key reaches 1e10.
		if id >= 1000000000000000 {
			wireID = strconv.FormatInt(id, 10)
		}
		a = append(a, wireID, r.Attributes[strconv.FormatInt(id, 10)])
	}
	return a, nil
}
