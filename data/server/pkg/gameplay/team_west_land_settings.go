package gameplay

// TeamWestLandUISetting validates only original-client preferences and animation
// state. Team, chapter, score, energy and rewards remain server-owned.
func TeamWestLandUISetting(id, value int64) error {
	base, index := id%100000, id/100000
	switch base {
	case 8330:
		if index == 0 && value == 867 {
			return nil
		}
	case 3330, 4330, 5330, 6330:
		if index == 0 && value >= 0 && value <= 1 {
			return nil
		}
	case 7330:
		// The client uses helpers 1..5; scalar zero is its period reset.
		if index == 0 && value == 0 || index >= 1 && index <= 5 && value >= 0 && value <= 1 {
			return nil
		}
	case 14330:
		// This is an animation nesting counter, not a Boolean.
		if index == 0 && value >= 0 && value <= 2147483647 {
			return nil
		}
	}
	return Deny("invalid west land UI setting")
}
