package gameplay

import (
	"encoding/json"
	"fmt"
	"shiguang/pkg/storage"
)

type limitedReceipt struct {
	Sequence    int64
	Fingerprint string
	Reply       json.RawMessage
}

// Shared by local event mutations; call inside the authoritative role transaction.
func (e *Engine) LimitedReceipt(r *storage.Role, nonce string, seq int64, op string, args any, run func(*storage.Role) (any, error)) (any, error) {
	if !SeaTreasureNonceLive(nonce, e.Sec()) || seq <= 0 || seq > 9007199254740991 {
		return nil, Deny("expired activity request")
	}
	fingerprint, err := json.Marshal([]any{op, args})
	if err != nil {
		return nil, err
	}
	receipts, err := readPrivate[map[string]limitedReceipt](r, "limited-receipts:v1")
	if err != nil {
		return nil, err
	}
	if receipts == nil {
		receipts = map[string]limitedReceipt{}
	}
	for key := range receipts {
		if !SeaTreasureNonceLive(key, e.Sec()) {
			delete(receipts, key)
		}
	}
	if old, ok := receipts[nonce]; ok {
		if seq < old.Sequence {
			return nil, Deny("stale activity request")
		}
		if seq == old.Sequence {
			if old.Fingerprint != string(fingerprint) {
				return nil, Deny("activity sequence reused")
			}
			var out any
			err = json.Unmarshal(old.Reply, &out)
			return out, err
		}
	} else if len(receipts) >= 512 {
		return nil, Deny("activity session receipt limit")
	}
	// JSON clone ensures engine-level refusals do not leak a partial award or data map.
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var clone storage.Role
	if err = json.Unmarshal(raw, &clone); err != nil {
		return nil, err
	}
	out, err := run(&clone)
	if err != nil {
		return nil, err
	}
	reply, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	if len(reply) > 262144 {
		return nil, fmt.Errorf("activity response exceeds receipt bound")
	}
	receipts[nonce] = limitedReceipt{seq, string(fingerprint), reply}
	if err = writePrivate(&clone, "limited-receipts:v1", receipts); err != nil {
		return nil, err
	}
	*r = clone
	return out, nil
}
