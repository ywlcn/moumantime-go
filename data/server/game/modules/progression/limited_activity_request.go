package progression

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"sync"
)

// All limited-event adapters share these Session fields and therefore this lock.
var limitedSessionNonceMu sync.Mutex

func limitedActivityRequest(s *message.Session, e *gameplay.Engine, sequence int64) (nonce string, stale bool, err error) {
	limitedSessionNonceMu.Lock()
	defer limitedSessionNonceMu.Unlock()
	if !gameplay.SeaTreasureNonceLive(s.LimitedRequestNonce, e.Sec()) {
		var b [16]byte
		if _, err = rand.Read(b[:]); err != nil {
			return
		}
		s.LimitedRequestNonce = fmt.Sprintf("%016x", e.Sec()) + hex.EncodeToString(b[:])
		s.LimitedSequenceFloor = s.LimitedSequenceMax
	}
	nonce = s.LimitedRequestNonce
	stale = sequence <= s.LimitedSequenceFloor
	if sequence > s.LimitedSequenceMax {
		s.LimitedSequenceMax = sequence
	}
	return
}
