package progression

import (
	"math"
	"shiguang/game/message"
)

// Native getCanRepairValue is a division without Math.floor. Durability in
// this server is integral, so only the affordable whole points are repaired.
func songRepairCount(value any) (int64, bool) {
	if n, ok := message.Integer(value); ok {
		return n, n > 0 && n <= 9007199254740991
	}
	var x float64
	switch v := value.(type) {
	case float64:
		x = v
	case float32:
		x = float64(v)
	default:
		return 0, false
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || x < 1 || x > 9007199254740991 {
		return 0, false
	}
	return int64(math.Floor(x)), true
}
