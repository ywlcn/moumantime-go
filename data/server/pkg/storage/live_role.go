package storage

import (
	"bytes"
	"encoding/json"
)

// liveRole keeps the derived combat lists and the last successful Sync across
// requests. Those fields are not stored in the role JSON, so every login
// request was rebuilding them from scratch.
type liveRole struct {
	version                                                             int64
	payload                                                             []byte
	decoded                                                             *Role
	memo                                                                map[string]any
	revision, records, syncedRevision, synced, derivedSec, unlockSynced int64
	stamp, derivedStamp                                                 uint64
	valid                                                               bool
}

// LoadLive returns the in-process role without touching MySQL/Redis. Heartbeat
// PollChanges uses this so a busy database cannot freeze the websocket loop.
func (s *Store) LoadLive(account string) (*Role, bool) {
	if s == nil || account == "" {
		return nil, false
	}
	value, ok := s.liveRoles.Load(account)
	if !ok {
		return nil, false
	}
	live := value.(*liveRole)
	if live.version <= 0 || len(live.payload) == 0 {
		return nil, false
	}
	var role *Role
	if live.decoded != nil {
		role = clonePersistedRole(live.decoded)
	} else {
		role = &Role{}
		if json.Unmarshal(live.payload, role) != nil || role.Account != account {
			return nil, false
		}
	}
	if role == nil || role.Account != account {
		return nil, false
	}
	s.restoreLive(account, live.version, live.payload, role)
	return role, true
}

func cloneEffectMemo(memo map[string]any) map[string]any {
	if memo == nil {
		return nil
	}
	out := make(map[string]any, len(memo))
	for key, value := range memo {
		out[key] = value
	}
	return out
}

func (s *Store) livePayload(account string, version int64) ([]byte, bool) {
	if s == nil || account == "" || version <= 0 {
		return nil, false
	}
	value, ok := s.liveRoles.Load(account)
	if !ok {
		return nil, false
	}
	live := value.(*liveRole)
	if live.version != version || len(live.payload) == 0 {
		return nil, false
	}
	return live.payload, true
}

func (s *Store) rememberLive(account string, version int64, payload []byte, role *Role) {
	if s == nil || role == nil || account == "" || version <= 0 || len(payload) == 0 {
		return
	}
	s.liveRoles.Store(account, &liveRole{
		version:        version,
		payload:        append([]byte(nil), payload...),
		decoded:        clonePersistedRole(role),
		memo:           cloneEffectMemo(role.EffectMemo),
		revision:       role.Revision,
		records:        role.Records,
		syncedRevision: role.SyncedRevision,
		synced:         role.SyncedSec,
		stamp:          role.SyncedStamp,
		valid:          role.SyncValid,
		derivedStamp:   role.DerivedStamp,
		derivedSec:     role.DerivedSec,
		unlockSynced:   role.UnlockSyncedSec,
	})
}

func (s *Store) restoreLive(account string, version int64, payload []byte, role *Role) {
	if s == nil || role == nil || account == "" {
		return
	}
	value, ok := s.liveRoles.Load(account)
	if !ok {
		return
	}
	live := value.(*liveRole)
	if live.version != version || !bytes.Equal(live.payload, payload) {
		return
	}
	role.EffectMemo = cloneEffectMemo(live.memo)
	role.Revision = live.revision
	role.Records = live.records
	role.SyncedRevision = live.syncedRevision
	role.SyncedSec = live.synced
	role.SyncedStamp = live.stamp
	role.SyncValid = live.valid
	role.DerivedStamp = live.derivedStamp
	role.DerivedSec = live.derivedSec
	role.UnlockSyncedSec = live.unlockSynced
}

// cloneLiveRole copies the last committed role when its SQL version matches.
// version <= 0 accepts whatever this process last published.
func (s *Store) cloneLiveRole(account string, version int64) (*Role, bool) {
	if s == nil || account == "" {
		return nil, false
	}
	value, ok := s.liveRoles.Load(account)
	if !ok {
		return nil, false
	}
	live := value.(*liveRole)
	if live.decoded == nil || (version > 0 && live.version != version) {
		return nil, false
	}
	role := clonePersistedRole(live.decoded)
	if role == nil || role.Account != account {
		return nil, false
	}
	return role, true
}

// rememberCold keeps a read-only snapshot only when this process has not already
// published the account. A later commit must not be overwritten by a slower read.
func (s *Store) rememberCold(account string, version int64, payload []byte, role *Role) {
	if s == nil || role == nil || account == "" || version <= 0 || len(payload) == 0 {
		return
	}
	fresh := &liveRole{
		version:        version,
		payload:        append([]byte(nil), payload...),
		decoded:        clonePersistedRole(role),
		memo:           cloneEffectMemo(role.EffectMemo),
		revision:       role.Revision,
		records:        role.Records,
		syncedRevision: role.SyncedRevision,
		synced:         role.SyncedSec,
		stamp:          role.SyncedStamp,
		valid:          role.SyncValid,
		derivedStamp:   role.DerivedStamp,
		derivedSec:     role.DerivedSec,
		unlockSynced:   role.UnlockSyncedSec,
	}
	_, loaded := s.liveRoles.LoadOrStore(account, fresh)
	if loaded {
		return
	}
}

// clonePersistedRole copies durable fields. Attribute numbers are stored as
// float64 so callers see the same types json.Unmarshal produced.
func clonePersistedRole(r *Role) *Role {
	if r == nil {
		return nil
	}
	out := &Role{ID: r.ID, Account: r.Account}
	if len(r.Attributes) > 0 {
		out.Attributes = make(map[string]any, len(r.Attributes))
		for key, value := range r.Attributes {
			out.Attributes[key] = cloneJSONValue(value)
		}
	}
	if len(r.State) > 0 {
		out.State = make(map[string]int64, len(r.State))
		for key, value := range r.State {
			out.State[key] = value
		}
	}
	if len(r.Data) > 0 {
		out.Data = make(map[string]json.RawMessage, len(r.Data))
		for key, value := range r.Data {
			out.Data[key] = append(json.RawMessage(nil), value...)
		}
	}
	return out
}

func cloneJSONValue(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return v
		}
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for key, value := range x {
			out[key] = cloneJSONValue(value)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = cloneJSONValue(x[i])
		}
		return out
	default:
		return v
	}
}
