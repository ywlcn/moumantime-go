package gameplay

// Client ChessMap is seven rows by six columns. Coordinates in requests and
// animation records use x=column, y=row; the server owns every tile and match.
type musterBoard [7][6]int64
type musterPoint struct {
	X int `json:"x" msgpack:"x"`
	Y int `json:"y" msgpack:"y"`
}

func musterMatches(b musterBoard) []musterPoint {
	marked := [7][6]bool{}
	for y := 0; y < 7; y++ {
		for x := 0; x < 6; {
			end := x + 1
			for end < 6 && b[y][end] == b[y][x] {
				end++
			}
			if end-x >= 3 && b[y][x] > 0 && b[y][x] < 50 {
				for k := x; k < end; k++ {
					marked[y][k] = true
				}
			}
			x = end
		}
	}
	for x := 0; x < 6; x++ {
		for y := 0; y < 7; {
			end := y + 1
			for end < 7 && b[end][x] == b[y][x] {
				end++
			}
			if end-y >= 3 && b[y][x] > 0 && b[y][x] < 50 {
				for k := y; k < end; k++ {
					marked[k][x] = true
				}
			}
			y = end
		}
	}
	out := []musterPoint{}
	for y := 0; y < 7; y++ {
		for x := 0; x < 6; x++ {
			if marked[y][x] {
				out = append(out, musterPoint{x, y})
			}
		}
	}
	return out
}
func musterHint(b musterBoard) (musterPoint, musterPoint, []musterPoint, bool) {
	for y := 0; y < 7; y++ {
		for x := 0; x < 6; x++ {
			for _, d := range []musterPoint{{1, 0}, {0, 1}} {
				to := musterPoint{x + d.X, y + d.Y}
				if to.X >= 6 || to.Y >= 7 {
					continue
				}
				c := b
				c[y][x], c[to.Y][to.X] = c[to.Y][to.X], c[y][x]
				if matches := musterMatches(c); len(matches) > 0 {
					return musterPoint{x, y}, to, matches, true
				}
			}
		}
	}
	return musterPoint{}, musterPoint{}, nil, false
}
func newMusterBoard() (musterBoard, error) {
	for attempt := 0; attempt < 100; attempt++ {
		var b musterBoard
		for y := 0; y < 7; y++ {
			for x := 0; x < 6; x++ {
				for {
					v, err := randomBelow(4)
					if err != nil {
						return b, err
					}
					v++
					if x >= 2 && b[y][x-1] == v && b[y][x-2] == v || y >= 2 && b[y-1][x] == v && b[y-2][x] == v {
						continue
					}
					b[y][x] = v
					break
				}
			}
		}
		if _, _, _, ok := musterHint(b); ok {
			return b, nil
		}
	}
	return musterBoard{}, Deny("unable to generate playable board")
}
func musterDrop(b musterBoard, kills []musterPoint) (musterBoard, error) {
	for _, p := range kills {
		b[p.Y][p.X] = 0
	}
	for x := 0; x < 6; x++ {
		dst := 6
		for y := 6; y >= 0; y-- {
			if b[y][x] != 0 {
				b[dst][x] = b[y][x]
				dst--
			}
		}
		for y := dst; y >= 0; y-- {
			v, err := randomBelow(4)
			if err != nil {
				return b, err
			}
			b[y][x] = v + 1
		}
	}
	return b, nil
}
