package gameplay

import (
	"shiguang/pkg/storage"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const UnionMetadataKey = "union:metadata"

type UnionTrophy struct {
	TrophyTid int64 `json:"trophyTid" msgpack:"trophyTid"`
	At        int64 `json:"at" msgpack:"at"`
}
type UnionMetadata struct {
	Prefix      string        `json:"prefix"`
	MaxCount    int64         `json:"maxCount"`
	CountPeriod int64         `json:"countPeriod"`
	Trophies    []UnionTrophy `json:"trophies"`
	Month       int64         `json:"month"`
	MonthHonor  int64         `json:"monthHonor"`
}
type UnionMetadataRegistry map[int64]*UnionMetadata
type UnionLocalCache struct {
	Trophies   []UnionTrophy `json:"trophies" msgpack:"trophies"`
	MonthHonor int64         `json:"monthHonor" msgpack:"monthHonor"`
}

// Local compatibility event, deliberately separate from original live-ops rules.
// The shared activity framework handles its real same-prefix count and claims.
func UnionSameNameActivityDefinition() ActivityDefinition {
	return activityDefinitionByID(811)
}
func unionMetadataRead(shared *storage.Role) (UnionMetadataRegistry, error) {
	m, err := readPrivate[UnionMetadataRegistry](shared, UnionMetadataKey)
	if m == nil {
		m = UnionMetadataRegistry{}
	}
	return m, err
}
func unionMetadataFor(m UnionMetadataRegistry, id int64) *UnionMetadata {
	v := m[id]
	if v == nil {
		v = &UnionMetadata{Trophies: []UnionTrophy{}}
		m[id] = v
	}
	return v
}
func unionSameNames(g *UnionData, m *UnionMetadata, roles map[string]*storage.Role) ([]string, error) {
	out := []string{}
	for id, member := range g.Members {
		r := roles[member.Account]
		if r == nil || r.ID != id {
			return nil, ErrUnionParticipants
		}
		name, _ := r.Attributes["7001"].(string)
		if m.Prefix != "" && strings.HasPrefix(name, m.Prefix) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Run in the same shared/member transaction after join/leave/rename. This also
// clears old-union prefixes and prevents stale member snapshots from winning.
func (e *Engine) ProjectUnionMetadata(shared *storage.Role, roles map[string]*storage.Role) error {
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if strings.HasPrefix(r.Account, "\x00") {
			continue
		}
		g := u.ForRole(r.ID)
		if g == nil {
			r.Set(22052, 0)
			r.Set(23052, 0)
			r.Set(24052, "")
			continue
		}
		m := unionMetadataFor(metadata, g.ID)
		period, _, _ := e.activityPeriod()
		if m.CountPeriod != period {
			m.CountPeriod = period
			m.MaxCount = 0
		}
		names, err := unionSameNames(g, m, roles)
		if err != nil {
			return err
		}
		m.MaxCount = max(m.MaxCount, int64(len(names)))
		r.Set(22052, len(names))
		r.Set(23052, m.MaxCount)
		r.Set(24052, m.Prefix)
	}
	return writePrivate(shared, UnionMetadataKey, metadata)
}
func (e *Engine) UnionSameNameList(shared, actor *storage.Role, roles map[string]*storage.Role) ([]string, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("not in a union")
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return nil, err
	}
	return unionSameNames(g, unionMetadataFor(metadata, g.ID), roles)
}
func (e *Engine) UnionRenameMember(shared, actor *storage.Role, roles map[string]*storage.Role, prefix, name string, known []*storage.Role, names *storage.Role) error {
	u, err := ReadUnions(shared)
	if err != nil {
		return err
	}
	g := u.ForRole(actor.ID)
	if g == nil || g.Leader != actor.ID || Get(actor, Key(2004, 116)) == 0 {
		return Deny("union leader permission required")
	}
	if !e.activityOpen() {
		return Deny("same-name activity not active")
	}
	if !unionText(prefix, 1, int(e.Config.Constants.N("UNION_PREFIX_MAX_LENGTH"))) || len(utf16.Encode([]rune(prefix))) > 2 {
		return Deny("invalid union name prefix")
	}
	full := prefix + name
	index, err := readPrivate[map[string]int64](names, "names")
	if err != nil {
		return err
	}
	if index == nil {
		index = map[string]int64{}
	}
	// Committed names seed reservations; the shared name ledger serializes two
	// union leaders choosing the same new name concurrently.
	for _, r := range known {
		n, _ := r.Attributes["7001"].(string)
		if n == full && r.ID != actor.ID && Get(r, 1061) == Get(actor, 1061) {
			return Deny("role name already used")
		}
	}
	key := strings.Join([]string{strconv.FormatInt(Get(actor, 1061), 10), full}, ":")
	if owner := index[key]; owner > 0 && owner != actor.ID {
		return Deny("role name already reserved")
	}
	old, _ := actor.Attributes["7001"].(string)
	oldKey := strconv.FormatInt(Get(actor, 1061), 10) + ":" + old
	if err := e.Rename(actor, full); err != nil {
		return err
	}
	if index[oldKey] == actor.ID {
		delete(index, oldKey)
	}
	index[key] = actor.ID
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return err
	}
	unionMetadataFor(metadata, g.ID).Prefix = prefix
	if err := writePrivate(shared, UnionMetadataKey, metadata); err != nil {
		return err
	}
	if err := writePrivate(names, "names", index); err != nil {
		return err
	}
	return e.ProjectUnionMetadata(shared, roles)
}
func (e *Engine) UnionMetadataCache(shared, actor *storage.Role) (*UnionLocalCache, error) {
	u, err := ReadUnions(shared)
	if err != nil {
		return nil, err
	}
	g := u.ForRole(actor.ID)
	if g == nil {
		return nil, Deny("not in a union")
	}
	metadata, err := unionMetadataRead(shared)
	if err != nil {
		return nil, err
	}
	m := unionMetadataFor(metadata, g.ID)
	now := time.Unix(e.Sec(), 0).UTC().Add(8 * time.Hour)
	month := int64(now.Year()*100 + int(now.Month()))
	honor := int64(0)
	if m.Month == month {
		honor = m.MonthHonor
	}
	out := &UnionLocalCache{Trophies: append([]UnionTrophy{}, m.Trophies...), MonthHonor: honor}
	sort.Slice(out.Trophies, func(i, j int) bool { return out.Trophies[i].At > out.Trophies[j].At })
	return out, nil
}
