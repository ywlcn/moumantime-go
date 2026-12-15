package gameplay

// One use can cover a full stack. Random draws stay lower because each draw
// reads the system random source.
const (
	maxConsumableCount       int64 = 1000000
	maxRandomConsumableCount int64 = 100000
)
