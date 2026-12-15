package progression

import (
	"shiguang/game/message"
	"shiguang/pkg/gameplay"
	"sync"
	"testing"
	"time"
)

func TestLimitedActivitySharedSessionIdentity(t *testing.T) {
	now := time.Unix(1792411200, 0)
	e := &gameplay.Engine{Now: func() time.Time { return now }}
	s := &message.Session{}
	var wg sync.WaitGroup
	nonces := make(chan string, 64)
	for i := int64(1); i <= 64; i++ {
		wg.Add(1)
		go func(seq int64) {
			defer wg.Done()
			n, stale, err := limitedActivityRequest(s, e, seq)
			if err != nil || stale {
				t.Error(err, stale)
			}
			nonces <- n
		}(i)
	}
	wg.Wait()
	close(nonces)
	unique := map[string]bool{}
	for n := range nonces {
		unique[n] = true
	}
	if len(unique) != 1 || s.LimitedSequenceMax != 64 {
		t.Fatal("split nonce", len(unique), s.LimitedSequenceMax)
	}
	now = now.Add(8 * 24 * time.Hour)
	_, stale, err := limitedActivityRequest(s, e, 64)
	if err != nil || !stale {
		t.Fatal("expired floor", err)
	}
	_, stale, err = limitedActivityRequest(s, e, 65)
	if err != nil || stale {
		t.Fatal("fresh sequence", err)
	}
}
