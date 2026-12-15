package storage

import (
	"encoding/json"
	"sort"
)

// persistEqual reports whether durable role fields match. Attribute writes always
// bump Revision via Set, so the bag itself is not scanned. Private Data blobs
// compare as JSON values so object-key reorder does not force a rewrite.
func persistEqual(before, after *Role) bool {
	if before == nil || after == nil {
		return before == after
	}
	if before.Revision != after.Revision || before.Records != after.Records {
		return false
	}
	if len(before.State) != len(after.State) {
		return false
	}
	for key, value := range before.State {
		if after.State[key] != value {
			return false
		}
	}
	if len(before.Data) != len(after.Data) {
		return false
	}
	keys := make([]string, 0, len(before.Data))
	for key := range before.Data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		left, right := before.Data[key], after.Data[key]
		same, err := equalJSONState(left, right)
		if err != nil || !same {
			// Fallback: exact bytes when JSON parse fails.
			if err != nil && jsonRawEqual(left, right) {
				continue
			}
			return false
		}
	}
	return true
}

func jsonRawEqual(a, b json.RawMessage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// clonePersistView copies only the fields persistEqual reads.
func clonePersistView(r *Role) *Role {
	if r == nil {
		return nil
	}
	out := &Role{Revision: r.Revision, Records: r.Records}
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
