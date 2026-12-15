package gameplay

import (
	"shiguang/pkg/storage"
	"strings"
)

// LaurelUISetting stores display preferences only. Counts, rewards and the
// current paid prayer are always read from the server-owned laurel state.
func (e *Engine) LaurelUISetting(actor *storage.Role, id int64, value any) error {
	if Get(actor, Key(2004, 6151)) == 0 || id >= 100000 {
		return Deny("laurel display locked")
	}
	if id == 2312 {
		text, ok := value.(string)
		if !ok || len(text) != 25 {
			return Deny("invalid laurel flower positions")
		}
		parts := strings.Split(text, "|")
		if len(parts) != 13 {
			return Deny("invalid laurel flower positions")
		}
		for _, bit := range parts {
			if bit != "0" && bit != "1" {
				return Deny("invalid laurel flower positions")
			}
		}
		actor.Set(id, text)
		return nil
	}
	var n int64
	switch v := value.(type) {
	case bool:
		if v {
			n = 1
		}
	case int:
		n = int64(v)
	case int64:
		n = v
	case float64:
		if v < 0 || v > 9007199254740991 || v != float64(int64(v)) {
			return Deny("invalid laurel display value")
		}
		n = int64(v)
	default:
		return Deny("invalid laurel display value")
	}
	if id == 3312 {
		period, _, _ := e.activityPeriod()
		if n != period*1000 {
			return Deny("invalid laurel display period")
		}
		actor.Set(id, n)
		return nil
	}
	if n < 0 || n > 1 {
		return Deny("invalid laurel display flag")
	}
	switch id {
	case 1312:
		s, err := e.laurelState(actor)
		if err != nil {
			return err
		}
		if !s.Settled && (n == 1) != s.Ten {
			return Deny("cannot change paid laurel prayer mode")
		}
	case 6312, 7312, 8312, 9312, 10312, 11312, 13312, 14312:
		// Native animation flags can be flushed after openBox commits its award.
		// These flags never select a box, settle a prayer, or grant inventory.
	default:
		return Deny("laurel attribute is server-owned")
	}
	actor.Set(id, n != 0)
	return nil
}
